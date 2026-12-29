package host

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// clickhouseMount is where ClickHouse's volume is mounted.
	clickhouseMount = "/var/lib/ws/signoz/clickhouse"
	// clickhouseImage is the volume's image.
	clickhouseImage = "/var/lib/ws/signoz/clickhouse.img"
	// filler fills the volume, at its root and not in data.
	filler = clickhouseMount + "/filler"
	// volumeBound bounds a run of ws's volume of SigNoz, which grows the image and its ext4.
	volumeBound = 5 * time.Minute
	// floorBytes is the free space that ClickHouse's disk keeps: 256 MiB.
	floorBytes = 256 * mib
	// slackBytes is what ClickHouse may write between two readings of the free space: 64 MiB.
	slackBytes = 64 * mib
)

// volumeInsert inserts the probe's log, three days old, in a partition of its own day.
var volumeInsert = clickhouse(`INSERT INTO signoz_logs.logs_v2 (ts_bucket_start, timestamp, body)
        SELECT intDiv(toUnixTimestamp(now() - INTERVAL 3 DAY), 1800) * 1800,
            toUnixTimestamp64Nano(now64(9) - INTERVAL 3 DAY), 'ws volume probe'`)

// loopSource matches a loop device as findmnt names the source of a mount.
var loopSource = regexp.MustCompile(`(?m)^/dev/loop[0-9]+ `)

// volume gives the arguments of ws's volume of SigNoz.
func volume(args ...string) []string {
	return append([]string{ws, "ubuntu", "host", "signoz", "volume"}, args...)
}

// signozVolume checks ClickHouse's volume (ubuntu/roles/signoz/README.md#the-volume). The data sits
// on it, it grows under a running ClickHouse, and a full one stops the inserts alone. It leaves the
// volume and the values at 3 GiB, as a volume never shrinks.
func signozVolume(t *testing.T) {
	t.Helper()
	e2e.Script(t, "ClickHouse's volume holds the data, grows, and caps a full disk", func(t *testing.T) {
		ctx := t.Context()
		// The runner's root is a disk of its own size, which the log of a run does not show otherwise.
		e2e.Fatal(t, loud(ctx, e2e.Bound, "df", "-h", "/"))
		e2e.Check(t, "the volume is an ext4 on a loop device at its mount point", onLoop)
		e2e.Check(t, "ClickHouse's data is a bind of the volume's data directory", printing("bind "+clickhouseMount+"/data",
			"docker", "inspect", "-f", `{{range .Mounts}}{{if eq .Destination "/var/lib/clickhouse"}}{{.Type}} {{.Source}}{{end}}{{end}}`,
			clickhouseName))
		e2e.Check(t, "the data directory is ClickHouse's own", printing("101:101", "stat", "-c", "%u:%g", clickhouseMount+"/data"))
		e2e.Check(t, "the image holds every block of its size", imageHeld)
		e2e.Check(t, "ClickHouse's disk keeps 256 MiB free", floorTook)

		e2e.Fatal(t, e2e.Run(ctx, "sed", "-i", "s/^WS_SIGNOZ_STORAGE_CAP_GIB: .*/WS_SIGNOZ_STORAGE_CAP_GIB: 3/", valuesFile).Exits(0))
		e2e.Must(t, "the volume takes the larger size", func(ctx context.Context) error {
			return loud(ctx, volumeBound, volume()...)
		})
		e2e.Check(t, "the ext4 grew to the larger size", grown)
		e2e.Check(t, "ClickHouse runs through the growth", printing("true", "docker", "inspect", "-f", "{{.State.Running}}", clickhouseName))
		e2e.Check(t, "the grown image holds every block of its size", imageHeld)
		e2e.Check(t, "a check finds the volume as wanted", func(ctx context.Context) error {
			return loud(ctx, volumeBound, volume("--check")...)
		})
		e2e.Check(t, "the larger size is wanted again", func(ctx context.Context) error {
			return loud(ctx, volumeBound, volume("--check")...)
		})

		// The timer's trim would meet the filler, fail its unit and may drop the probe, so the timer
		// stops for the case and starts after it. A trim under way ends first.
		e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) {
			_ = os.Remove(filler)
			_ = loud(ctx, e2e.Bound, "systemctl", "start", "ws-signoz-trim.timer")
		})
		e2e.Fatal(t, timerOff(ctx, trimBound, "ws-signoz-trim.timer", "ws-signoz-trim.service"))
		e2e.Must(t, "an insert succeeds on a volume with room", ran(volumeInsert...))
		rootBefore, err := availBytes(ctx, "/")
		e2e.Fatal(t, err)
		room, err := availBytes(ctx, clickhouseMount)
		e2e.Fatal(t, err)
		// The filler leaves 128 MiB, under the floor.
		e2e.Fatal(t, e2e.Run(ctx, "fallocate", "-l", strconv.FormatInt(room-128*mib, 10), filler).Exits(0))
		e2e.Check(t, "an insert fails on a full volume with no space", func(ctx context.Context) error {
			return failsSaying(ctx, e2e.Cmd{Args: volumeInsert}, "NOT_ENOUGH_SPACE")
		})
		e2e.Check(t, "the root's free space did not go to the filler", func(ctx context.Context) error {
			rootAfter, err := availBytes(ctx, "/")
			if err != nil {
				return err
			}
			if rootBefore-rootAfter >= slackBytes {
				return fmt.Errorf("the root's free space fell by %d bytes, from %d", rootBefore-rootAfter, rootBefore)
			}
			return nil
		})
		e2e.Must(t, "a drop of the probe's partition succeeds on a full volume", dropProbe)
		if err := os.Remove(filler); !errors.Is(err, fs.ErrNotExist) {
			e2e.Fatal(t, err)
		}
		e2e.Must(t, "an insert succeeds again once the filler goes", ran(volumeInsert...))
		e2e.Must(t, "the probe's partition drops again", dropProbe)
	})
}

// onLoop holds where the volume's mount point is an ext4 on a loop device.
func onLoop(ctx context.Context) error {
	mounted, err := text(ctx, "findmnt", "-n", "-o", "SOURCE,FSTYPE", "--mountpoint", clickhouseMount)
	if err != nil {
		return err
	}
	return e2e.Equal(loopSource.ReplaceAllString(mounted, "loop "), "loop ext4")
}

// statfs gives the counts that stat -f prints in format, each times the fs's block size.
func statfs(ctx context.Context, format, path string) (int64, error) {
	out, err := text(ctx, "stat", "-f", "-c", format+" %S", path)
	if err != nil {
		return 0, err
	}
	fields := strings.Fields(out)
	if len(fields) != 2 {
		return 0, fmt.Errorf("stat -f -c %q %s printed %q", format+" %S", path, out)
	}
	blocks, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return 0, err
	}
	size, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return 0, err
	}
	return blocks * size, nil
}

// availBytes gives the free space of the fs that holds path, as a user other than root sees it.
func availBytes(ctx context.Context, path string) (int64, error) {
	return statfs(ctx, "%a", path)
}

// imageHeld holds where the volume's image takes every block of its size. ext4 may still zero a
// short tail of an extent by a zero-out, so a thousandth of the size is allowed.
func imageHeld(ctx context.Context) error {
	du, err := text(ctx, "du", "-B1", clickhouseImage)
	if err != nil {
		return err
	}
	used, err := strconv.ParseInt(strings.Fields(du + " ")[0], 10, 64)
	if err != nil {
		return err
	}
	info, err := os.Stat(clickhouseImage)
	if err != nil {
		return err
	}
	if size := info.Size(); used < size-size/1000 {
		return fmt.Errorf("the image holds %d bytes of %d", used, size)
	}
	return nil
}

// floorTook holds where ClickHouse's disk shows the ext4's free space less the floor, within what
// ClickHouse writes between the two readings.
func floorTook(ctx context.Context) error {
	shown, err := text(ctx, clickhouse("SELECT toString(free_space) FROM system.disks WHERE name = 'default'")...)
	if err != nil {
		return err
	}
	free, err := strconv.ParseInt(shown, 10, 64)
	if err != nil {
		return err
	}
	avail, err := availBytes(ctx, clickhouseMount)
	if err != nil {
		return err
	}
	if off := free + floorBytes - avail; off >= slackBytes || off <= -slackBytes {
		return fmt.Errorf("ClickHouse's disk shows %d bytes free, and the ext4 %d: %d off its floor of %d", free, avail, off, floorBytes)
	}
	return nil
}

// grown holds where the ext4 takes more than 2.5 GiB and at most 3 GiB.
func grown(ctx context.Context) error {
	size, err := statfs(ctx, "%b", clickhouseMount)
	if err != nil {
		return err
	}
	if size <= 2684354560 || size > 3221225472 {
		return fmt.Errorf("the ext4 holds %d bytes, want more than 2684354560 and at most 3221225472", size)
	}
	return nil
}

// dropProbe drops the partition of the probe's day from SigNoz's logs.
func dropProbe(ctx context.Context) error {
	id, err := text(ctx, clickhouse(`SELECT toString(any(partition_id)) FROM system.parts WHERE active
        AND database = 'signoz_logs' AND table = 'logs_v2'
        AND toDateOrNull(extract(partition, '[0-9]{4}-[0-9]{2}-[0-9]{2}')) = today() - 3`)...)
	if err != nil {
		return err
	}
	return e2e.Run(ctx, clickhouse("ALTER TABLE signoz_logs.logs_v2 DROP PARTITION ID '"+id+"'")...).Exits(0)
}

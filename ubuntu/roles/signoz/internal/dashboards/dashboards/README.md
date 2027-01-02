# The dashboards

The signoz role keeps a dashboard in SigNoz for each name that [sync.go](../../../sync.go) lists,
from its file here: `host.json`, shown as Host, and `claude.json`, shown as Claude. A file's `name`
must be the file's name without `.json`, as a run checks. Host shows the machine's metrics,
temperatures and fans.

## Use

### Refreshing them

Each file is kept as SigNoz's API returns it, with the empty fields SigNoz adds, so that the role
can compare the two. A SigNoz that returns other fields would have the role replace a dashboard on
every run. After a change of SigNoz's image:

1. Unlock any dashboard locked in the UI, as the refresh stops at one.
2. Run `ws ubuntu host signoz sync`.
3. Refresh both files from the dashboards that SigNoz holds, in this directory:

   ```sh
   (
       set -eu
       url=http://127.0.0.1:3301/api/v2/dashboards
       list=$(curl -fsS "$url?sort=created_at&order=asc&limit=200")
       trap 'rm -f dashboard.json.tmp' EXIT
       for name in host claude; do
           id=$(printf '%s\n' "$list" | jq -r --arg name "$name" '
               first(.data.dashboards[] | select(.name == $name) | .id)
               // error("SigNoz lists no dashboard \($name)")')
           dashboard=$(curl -fsS "$url/$id")
           printf '%s\n' "$dashboard" | jq --arg name "$name" '.data
               | if .locked then error("\($name) is locked in SigNoz: unlock it, then run the role")
                 elif .name != $name or (.spec.display.name | type) != "string"
                 then error("SigNoz returned no dashboard \($name)")
                 else {schemaVersion, image, name, tags, spec} end' >dashboard.json.tmp
           mv dashboard.json.tmp "$name.json"
       done
   )
   ```

   It stops at the first failure, and leaves that file untouched: where SigNoz doesn't answer,
   lists no such dashboard, or holds one locked. The list gives 200 dashboards at most: where there
   are more, add `&offset=200` and so on.
4. Review `git diff`, and commit the files with the casting. Beyond the fields that SigNoz adds or
   drops, a change is an edit made in the UI, such as a variable's selected value. It would go into
   this public repository.
5. Run the role again: it must leave both dashboards as they are.

## Limits

Claude's dashboard shows what claude on the server cost and what it did, from the metrics and
events that claude sends. Its totals cover the range of the UI's time picker, and its bars are days
in UTC, the server's timezone.

- Cost is claude's estimate at API prices, which under a subscription is not what was billed.
- A metric's first bar counts its whole day, as SigNoz moves a query's start back to a whole step.
  So it can count time before the picker's start, which the totals leave out. Today's bar can lack
  the last five minutes, which SigNoz's query cache reads apart.
- Each panel sums the `increase` of claude's counters, which claude sends as deltas. Cumulative sums
  would show less, so the `claude` role removes a preference for them from claude's settings.
- The events come from SigNoz's logs, found by their body, as `claude_code.user_prompt`. SigNoz's
  filter takes `event.` for a context, so their `event.name` attribute finds nothing.
- No panel shows a prompt's text, a tool's input or a command, which sit in SigNoz's logs and
  traces. The dashboard has no variable, as one account reports here.

## License

`host.json` is SigNoz's Host Metrics dashboard, `hostmetrics/hostmetrics.json` in
[SigNoz/dashboards](https://github.com/SigNoz/dashboards) at commit `1fd19dd`, under the Apache
License 2.0 in [LICENSE](LICENSE), which covers `host.json` alone. This repository changed it:

- Its name is `host`, by which the role finds it, and it shows as Host, with a description of its
  own.
- The File system usage panel averages `system.filesystem.usage`, as the inode panel does. Its
  rate, which the original took, gives no rows: the collector sends the metric as a sum that goes
  up and down.
- A row of panels shows temperatures and fans from node_exporter: `node_hwmon_temp_celsius`,
  `node_hwmon_fan_rpm` and `node_thermal_zone_temp`.

`claude.json` is under this repository's MIT license.

# The alerts' checks

These checks try the host's alerts on a real host: what reaches a person where the host fails.
CI's `host` job sends them to a fake of Telegram's Bot API, so it proves neither Telegram's answer
nor a unit that systemd makes for one command. They follow [the real machine's checks](README.md),
which end at 35, and a failure reopens the issue of its part.

## Use

1. Set the host up, as [the real machine's checks](README.md) say, with its secrets holding the
   bot ([The bot](../runbook.md#the-bot)).
1. Take the steps of each check by hand, as root on the host, and note in the issue what a
   `Record:` asks.

## The checks

**36. The host's bot hears a failed unit and the doctor's verdict.**

- Run `ws ubuntu host notify test`. Its message arrives.
- Run `systemd-run --unit=ws-trial-notify -p Restart=no sh -c 'kill -KILL $$'`. One message
  arrives, naming `ws-trial-notify.service` and `signal`, as the host's drop-ins reach a transient
  unit too. Then run `systemctl reset-failed ws-trial-notify.service`.
- Stop a service of ws's, such as `systemctl stop ws-fans.service`, then run
  `systemctl start ws-doctor.service`. A message says `the doctor fails:` and names `units`. Start
  the service again and run the doctor's unit again: a message says `the doctor passes again`.
- Record: the three messages' first lines.

**37. smartd's warning reaches the host's bot.**

- On bare metal, run `systemctl is-active smartmontools.service`, which prints `active`.
- Write `/run/ws-trial-smartd.conf` with the one line
  `DEVICESCAN -m <nomailer> -M test -M exec /usr/local/sbin/ws-smartd-notify`, then run
  `smartd -q onecheck -c /run/ws-trial-smartd.conf`. A test message arrives for each drive, which
  names the drive, as `-M test` sends one at smartd's start through ws's hook. Then remove the
  file.
- Run `ws ubuntu host disks smart`, which prints `smart: no drive reports failing`.
- Record: the drives' count and a message's first line.

## Limits

- A check sends real messages to the bot's chat, and its steps by hand undo what they changed.

package guest

import (
	"context"
	"errors"
	"strings"
)

// jailUp holds where main's fail2ban runs its sshd jail, as the real machine's check 4 read it by
// ssh from the Mac.
func jailUp(ctx context.Context) error {
	status, err := text(ctx, "fail2ban-client", "status", "sshd")
	if err != nil {
		return err
	}
	if !strings.Contains(status, "Currently banned") {
		return errors.New("fail2ban's status of sshd holds no line of the banned")
	}
	return nil
}

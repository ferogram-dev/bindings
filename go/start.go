package ferogram

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// Prompter supplies one piece of login input, such as the code Telegram sent.
type Prompter func(ctx context.Context) (string, error)

var (
	stdin   = bufio.NewReader(os.Stdin)
	stdinMu sync.Mutex
)

// Prompt reads one line from standard input after printing label. The answer is echoed
// by the terminal, so it is not suited to a password on a shared screen.
func Prompt(label string) Prompter {
	return func(ctx context.Context) (string, error) {
		type answer struct {
			text string
			err  error
		}
		done := make(chan answer, 1)
		go func() {
			stdinMu.Lock()
			defer stdinMu.Unlock()
			fmt.Print(label)
			line, err := stdin.ReadString('\n')
			done <- answer{strings.TrimSpace(line), err}
		}()
		select {
		case a := <-done:
			if a.err != nil && a.text == "" {
				return "", a.err
			}
			return a.text, nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
}

// StartOptions says how Start logs in. Leave everything empty for an account that already has a session.
type StartOptions struct {
	// BotToken logs in as a bot. When set, nothing else is used.
	BotToken string
	// Phone, Code and Password answer the prompts of a user login. They default
	// to reading standard input. A code of "r" asks Telegram to send it again.
	Phone    Prompter
	Code     Prompter
	Password Prompter
	// QR switches to QR login. It is called with the login URL, again whenever
	// the token is renewed, and should display it as a QR code.
	QR func(ctx context.Context, url string)
	// Attempts limits wrong codes and passwords. The default is 5.
	Attempts int
}

// Start connects and logs in if the session is not authorized yet, then returns the account.
func (c *Client) Start(ctx context.Context, o StartOptions) (*Self, error) {
	if err := c.Connect(ctx); err != nil {
		return nil, err
	}
	if ok, err := c.IsAuthorized(ctx); err != nil {
		return nil, err
	} else if ok {
		return c.GetMe(ctx)
	}
	if o.BotToken != "" {
		if _, err := c.BotSignIn(ctx, o.BotToken); err != nil {
			return nil, err
		}
		return c.GetMe(ctx)
	}
	if o.Attempts <= 0 {
		o.Attempts = 5
	}
	var (
		res *LoginResult
		err error
	)
	if o.QR != nil {
		res, err = c.loginQR(ctx, o.QR)
	} else {
		res, err = c.loginPhone(ctx, o)
	}
	if err != nil {
		return nil, err
	}
	if res.Status == StatusPasswordRequired {
		if err := c.loginPassword(ctx, o, res.Hint); err != nil {
			return nil, err
		}
	}
	return c.GetMe(ctx)
}

func (c *Client) loginPhone(ctx context.Context, o StartOptions) (*LoginResult, error) {
	phone := o.Phone
	if phone == nil {
		phone = Prompt("phone: ")
	}
	code := o.Code
	if code == nil {
		code = Prompt("code (r = resend): ")
	}
	number, err := phone(ctx)
	if err != nil {
		return nil, err
	}
	res, err := c.RequestLoginCode(ctx, number)
	if err != nil {
		return nil, err
	}
	for wrong := 0; res.Status == StatusCodeRequired; {
		entered, err := code(ctx)
		if err != nil {
			return nil, err
		}
		if strings.EqualFold(strings.TrimSpace(entered), "r") {
			if res, err = c.ResendCode(ctx, ""); err != nil {
				return nil, err
			}
			continue
		}
		next, err := c.SignIn(ctx, strings.TrimSpace(entered))
		if errors.Is(err, ErrAuth) {
			if wrong++; wrong >= o.Attempts {
				return nil, err
			}
			fmt.Fprintln(os.Stderr, "wrong code, try again")
			continue
		}
		if err != nil {
			return nil, err
		}
		res = next
	}
	return res, nil
}

// qrPollInterval is how often QRCheck runs while waiting for a scan.
var qrPollInterval = time.Second

func (c *Client) loginQR(ctx context.Context, show func(context.Context, string)) (*LoginResult, error) {
	shown := ""
	for {
		tok, err := c.QRLogin(ctx)
		if err != nil {
			return nil, err
		}
		if tok.URL != shown {
			shown = tok.URL
			show(ctx, tok.URL)
		}
		for i := 0; i < 5; i++ {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(qrPollInterval):
			}
			res, err := c.QRCheck(ctx)
			if err != nil {
				return nil, err
			}
			if res.Status != StatusPending {
				return res, nil
			}
		}
	}
}

func (c *Client) loginPassword(ctx context.Context, o StartOptions, hint string) error {
	password := o.Password
	if password == nil {
		label := "2FA password: "
		if hint != "" {
			label = "2FA password (hint: " + hint + "): "
		}
		password = Prompt(label)
	}
	for wrong := 0; ; {
		pw, err := password(ctx)
		if err != nil {
			return err
		}
		_, err = c.CheckPassword(ctx, pw)
		if errors.Is(err, ErrAuth) {
			if wrong++; wrong >= o.Attempts {
				return err
			}
			fmt.Fprintln(os.Stderr, "wrong password, try again")
			continue
		}
		return err
	}
}

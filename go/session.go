package ferogram

import "context"

// Self is the logged in account, as returned by GetMe.
type Self struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
	Phone     string `json:"phone"`
	Bot       bool   `json:"bot"`
}

// LoginStatus values returned by the login calls.
const (
	StatusOK               = "ok"
	StatusAuthorized       = "authorized"
	StatusCodeRequired     = "code_required"
	StatusPasswordRequired = "password_required"
)

// LoginResult is the reply of the phone login calls. Which fields are set depends on Status.
type LoginResult struct {
	Status        string `json:"status"`
	Name          string `json:"name"`
	Phone         string `json:"phone"`
	PhoneCodeHash string `json:"phone_code_hash"`
	Hint          string `json:"hint"`
}

func (c *Client) IsAuthorized(ctx context.Context) (bool, error) {
	var r struct {
		Authorized bool `json:"authorized"`
	}
	err := c.CallInto(ctx, "is_authorized", nil, &r)
	return r.Authorized, err
}

// BotSignIn logs in with a bot token and returns the bot's name.
func (c *Client) BotSignIn(ctx context.Context, token string) (string, error) {
	var r LoginResult
	err := c.CallInto(ctx, "bot_sign_in", map[string]string{"token": token}, &r)
	return r.Name, err
}

func (c *Client) RequestLoginCode(ctx context.Context, phone string) (*LoginResult, error) {
	var r LoginResult
	if err := c.CallInto(ctx, "request_login_code", map[string]string{"phone": phone}, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// SignIn sends the code. A wrong code returns ErrAuth and can be retried.
func (c *Client) SignIn(ctx context.Context, code string) (*LoginResult, error) {
	var r LoginResult
	if err := c.CallInto(ctx, "sign_in", map[string]string{"code": code}, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// CheckPassword finishes a login that answered StatusPasswordRequired.
func (c *Client) CheckPassword(ctx context.Context, password string) (*LoginResult, error) {
	var r LoginResult
	if err := c.CallInto(ctx, "check_password", map[string]string{"password": password}, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

func (c *Client) GetMe(ctx context.Context) (*Self, error) {
	var me Self
	if err := c.CallInto(ctx, "get_me", nil, &me); err != nil {
		return nil, err
	}
	return &me, nil
}

// ExportSessionString returns the session as a string that can go into Config.SessionString.
func (c *Client) ExportSessionString(ctx context.Context) (string, error) {
	var r struct {
		Session string `json:"session"`
	}
	err := c.CallInto(ctx, "export_session_string", nil, &r)
	return r.Session, err
}

func (c *Client) SaveSession(ctx context.Context) error {
	return c.CallInto(ctx, "save_session", nil, nil)
}

func (c *Client) SignOut(ctx context.Context) error {
	return c.CallInto(ctx, "sign_out", nil, nil)
}

// StatusPending is returned by QRCheck while nobody has scanned the code yet.
const StatusPending = "pending"

// ResendCode asks Telegram to send the login code again, usually by another channel.
// Call RequestLoginCode first. reason may be empty.
func (c *Client) ResendCode(ctx context.Context, reason string) (*LoginResult, error) {
	args := map[string]string{}
	if reason != "" {
		args["reason"] = reason
	}
	var r LoginResult
	if err := c.CallInto(ctx, "resend_code", args, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// SignInWith continues a login that was started in another process, for example
// by an earlier web request. phone and phoneCodeHash come from RequestLoginCode.
func (c *Client) SignInWith(ctx context.Context, phone, phoneCodeHash, code string) (*LoginResult, error) {
	args := map[string]string{"phone": phone, "phone_code_hash": phoneCodeHash, "code": code}
	var r LoginResult
	if err := c.CallInto(ctx, "sign_in", args, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// QRToken is a login token to show as a QR code (or open as a link) on a device that is already signed in.
type QRToken struct {
	URL     string `json:"url"`
	Expires int64  `json:"expires"`
}

// QRLogin starts a QR login. Show the URL as a QR code and poll QRCheck.
func (c *Client) QRLogin(ctx context.Context) (*QRToken, error) {
	var t QRToken
	if err := c.CallInto(ctx, "qr_login", nil, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

// QRCheck reports StatusPending until the code is scanned, then StatusOK, or
// StatusPasswordRequired for accounts with two-step verification.
func (c *Client) QRCheck(ctx context.Context) (*LoginResult, error) {
	var r LoginResult
	if err := c.CallInto(ctx, "qr_check", nil, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

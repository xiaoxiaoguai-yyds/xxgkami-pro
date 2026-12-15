package model

import (
	"encoding/json"
	"strings"
)

// LoginRequest covers both admin and user login.
type LoginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
	TotpCode string `json:"totpCode"`
	Code     string `json:"code"`
}

type RegisterRequest struct {
	Username  string `json:"username"`
	Email     string `json:"email"`
	Password  string `json:"password"`
	EmailCode string `json:"emailCode"`
	Code      string `json:"code"`
	Nickname  string `json:"nickname"`
	Phone     string `json:"phone"`
}

type RegisterBindRequest struct {
	RegisterToken string `json:"registerToken"`
	Username      string `json:"username"`
	Email         string `json:"email"`
	Password      string `json:"password"`
	EmailCode     string `json:"emailCode"`
	Code          string `json:"code"`
	Phone         string `json:"phone"`
}

type ResetPasswordRequest struct {
	Username    string `json:"username"`
	Email       string `json:"email"`
	Code        string `json:"code"`
	EmailCode   string `json:"emailCode"`
	NewPassword string `json:"newPassword"`
	Password    string `json:"password"`
}

type TokenRefreshRequest struct {
	RefreshToken string `json:"refreshToken" binding:"required"`
}

type EmailCodeRequest struct {
	Email string `json:"email" binding:"required"`
	Type  string `json:"type"`
}

type CreateOrderRequest struct {
	UserID        uint    `json:"userId"`
	Username      string  `json:"username"`
	CardType      string  `json:"cardType"`
	CardSpec      string  `json:"cardSpec"`
	PricingID     uint    `json:"pricingId"`
	Quantity      int     `json:"quantity"`
	PaymentMethod string  `json:"paymentMethod"`
	Email         string  `json:"email"`
	UnitPrice     float64 `json:"unitPrice"`
}

type CreateCardsRequest struct {
	Count                  int    `json:"count"`
	CardType               string `json:"card_type"`
	Duration               int    `json:"duration"`
	TotalCount             int    `json:"total_count"`
	VerifyMethod           string `json:"verify_method"`
	EncryptionType         string `json:"encryption_type"`
	AllowReverify          int    `json:"allow_reverify"`
	AllowReverifySet       bool   `json:"-"`
	APIKeyID               *uint  `json:"api_key_id"`
	StackTimeIfSameMachine bool   `json:"stack_time_if_same_machine"`
	AllowSelfUnbind        bool   `json:"allow_self_unbind"`
}

type CardUseRequest struct {
	CardKey          string `json:"card_key"`
	CardKeyCamel     string `json:"cardKey"`
	DeviceID         string `json:"device_id"`
	DeviceIDCamel    string `json:"deviceId"`
	IPAddress        string `json:"ip_address"`
	MachineCode      string `json:"machine_code"`
	MachineCodeCamel string `json:"machineCode"`
	APIKey           string `json:"api_key"`
	APIKeyCamel      string `json:"apiKey"`
}

func (r *CardUseRequest) Normalize() {
	if r.CardKey == "" {
		r.CardKey = r.CardKeyCamel
	}
	if r.DeviceID == "" {
		r.DeviceID = r.DeviceIDCamel
	}
	if r.MachineCode == "" {
		r.MachineCode = r.MachineCodeCamel
	}
	if r.APIKey == "" {
		r.APIKey = r.APIKeyCamel
	}
}

type UpdateProfileRequest struct {
	Nickname string `json:"nickname"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Avatar   string `json:"avatar"`
}

type ChangePasswordRequest struct {
	OldPassword string `json:"oldPassword"`
	NewPassword string `json:"newPassword"`
}

type AdminUserRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Nickname string `json:"nickname"`
	Phone    string `json:"phone"`
	Status   int    `json:"status"`
	Role     string `json:"role"`
}

type ApiKeyRequest struct {
	Name                  string  `json:"name"`
	KeyName               string  `json:"keyName"`
	Description           string  `json:"description"`
	Status                *int    `json:"status"`
	EnableCardEncryption  *bool   `json:"enable_card_encryption"`
	RequireMachineCode    *bool   `json:"require_machine_code"`
	MachineSpecOnceConfig any     `json:"machine_spec_once_config"`
	WebhookConfig         *string `json:"webhook_config"`
	UpdateSpecConfig      bool    `json:"updateSpecConfig"`
	UpdateWebhookConfig   bool    `json:"updateWebhookConfig"`
}

type PricingRequest struct {
	Type        string  `json:"type"`
	Value       int     `json:"value"`
	Price       float64 `json:"price"`
	Description string  `json:"description"`
}

type OAuthClientRequest struct {
	Name         string `json:"name"`
	Scopes       string `json:"scopes"`
	RedirectURIs string `json:"redirectUris"`
	Status       int    `json:"status"`
}

// StringList accepts either a JSON string ("a,b") or a JSON array (["a","b"]).
// The frontend plugin form sends an array while older clients send a string.
type StringList []string

func (s *StringList) UnmarshalJSON(data []byte) error {
	var arr []string
	if err := json.Unmarshal(data, &arr); err == nil {
		*s = arr
		return nil
	}
	var str string
	if err := json.Unmarshal(data, &str); err != nil {
		return err
	}
	if str == "" {
		*s = nil
		return nil
	}
	*s = strings.Split(str, ",")
	return nil
}

func (s StringList) String() string { return strings.Join(s, ",") }

type PluginRequest struct {
	Name        string     `json:"name"`
	Version     string     `json:"version"`
	Description string     `json:"description"`
	Author      string     `json:"author"`
	EntryURL    string     `json:"entryUrl"`
	HookEvents  StringList `json:"hookEvents"`
	Config      string     `json:"config"`
	Status      *int       `json:"status"`
}

package model

import "time"

// Admin is a management account. Role supports RBAC (super_admin/admin/viewer).
type Admin struct {
	ID           uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	Username     string     `gorm:"column:username;size:50;uniqueIndex;not null" json:"username"`
	Password     string     `gorm:"column:password;size:255;not null" json:"-"`
	Email        string     `gorm:"column:email;size:100" json:"email"`
	Role         string     `gorm:"column:role;size:32;default:super_admin" json:"role"`
	TenantID     uint       `gorm:"column:tenant_id;default:1;index" json:"tenantId"`
	CreateTime   *time.Time `gorm:"column:create_time" json:"createTime"`
	LastLogin    *time.Time `gorm:"column:last_login" json:"lastLogin"`
	AccessToken  string     `gorm:"column:access_token;size:512" json:"-"`
	RefreshToken string     `gorm:"column:refresh_token;size:512" json:"-"`
	TotpSecret   string     `gorm:"column:totp_secret;size:255" json:"-"`
	TotpEnabled  bool       `gorm:"column:totp_enabled;default:false" json:"totpEnabled"`
}

func (Admin) TableName() string { return "admins" }

// User is an end customer account.
type User struct {
	ID            uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	Username      string     `gorm:"column:username;size:50;uniqueIndex;not null" json:"username"`
	Email         string     `gorm:"column:email;size:100;uniqueIndex" json:"email"`
	Password      string     `gorm:"column:password;size:255" json:"-"`
	Nickname      string     `gorm:"column:nickname;size:100" json:"nickname"`
	Avatar        string     `gorm:"column:avatar;size:500" json:"avatar"`
	Phone         string     `gorm:"column:phone;size:30" json:"phone"`
	Status        int        `gorm:"column:status;default:1" json:"status"`
	EmailVerified int        `gorm:"column:email_verified;default:0" json:"emailVerified"`
	TenantID      uint       `gorm:"column:tenant_id;default:1;index" json:"tenantId"`
	LastLoginTime *time.Time `gorm:"column:last_login_time" json:"lastLoginTime"`
	LastLoginIP   string     `gorm:"column:last_login_ip;size:50" json:"lastLoginIp"`
	LoginCount    int        `gorm:"column:login_count;default:0" json:"loginCount"`
	RegisterIP    string     `gorm:"column:register_ip;size:50" json:"registerIp"`
	CreateTime    *time.Time `gorm:"column:create_time" json:"createTime"`
	UpdateTime    *time.Time `gorm:"column:update_time" json:"updateTime"`
	AccessToken   string     `gorm:"column:access_token;size:512" json:"-"`
	RefreshToken  string     `gorm:"column:refresh_token;size:512" json:"-"`
	TotpSecret    string     `gorm:"column:totp_secret;size:255" json:"-"`
	TotpEnabled   bool       `gorm:"column:totp_enabled;default:false" json:"totpEnabled"`
}

func (User) TableName() string { return "users" }

// ApiKey is an API credential with optional encrypted-card / machine binding features.
type ApiKey struct {
	ID                    uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	KeyName               string     `gorm:"column:key_name;size:100" json:"keyName"`
	APIKey                string     `gorm:"column:api_key;size:64;uniqueIndex" json:"apiKey"`
	KeyValue              string     `gorm:"column:key_value;size:100;uniqueIndex" json:"keyValue"`
	Name                  string     `gorm:"column:name;size:100;default:API Key" json:"name"`
	Description           string     `gorm:"column:description;size:500" json:"description"`
	Status                int        `gorm:"column:status;default:1" json:"status"`
	CreateTime            *time.Time `gorm:"column:create_time" json:"createTime"`
	UpdateTime            *time.Time `gorm:"column:update_time" json:"updateTime"`
	LastUseTime           *time.Time `gorm:"column:last_use_time" json:"lastUseTime"`
	UseCount              int        `gorm:"column:use_count;default:0" json:"useCount"`
	WebhookConfig         string     `gorm:"column:webhook_config;type:text" json:"webhook_config"`
	EnableCardEncryption  bool       `gorm:"column:enable_card_encryption;default:false" json:"enable_card_encryption"`
	RequireMachineCode    bool       `gorm:"column:require_machine_code;default:false" json:"require_machine_code"`
	MachineSpecOnceConfig string     `gorm:"column:machine_spec_once_config;type:text" json:"machine_spec_once_config"`
	AssignedUsers         []User     `gorm:"-" json:"assignedUsers,omitempty"`
	UserCount             int        `gorm:"-" json:"userCount"`
	CardCount             int        `gorm:"-" json:"cardCount"`
}

func (ApiKey) TableName() string { return "api_keys" }

type UserAPIKey struct {
	ID         uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID     uint      `gorm:"column:user_id;index" json:"userId"`
	APIKeyID   uint      `gorm:"column:api_key_id;index" json:"apiKeyId"`
	AssignTime time.Time `gorm:"column:assign_time" json:"assignTime"`
}

func (UserAPIKey) TableName() string { return "user_api_keys" }

// Card represents a card key. JSON uses snake_case to stay compatible with the Vue frontend.
type Card struct {
	ID                     uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	CardKey                string     `gorm:"column:card_key;size:512;uniqueIndex" json:"card_key"`
	EncryptedKey           string     `gorm:"column:encrypted_key;size:255;index" json:"encrypted_key"`
	Status                 int        `gorm:"column:status;default:0;index" json:"status"`
	CreateTime             *time.Time `gorm:"column:create_time" json:"create_time"`
	UseTime                *time.Time `gorm:"column:use_time" json:"use_time"`
	ExpireTime             *time.Time `gorm:"column:expire_time" json:"expire_time"`
	Duration               int        `gorm:"column:duration;default:0" json:"duration"`
	VerifyMethod           string     `gorm:"column:verify_method;size:20;default:web" json:"verify_method"`
	AllowReverify          int        `gorm:"column:allow_reverify;default:1" json:"allow_reverify"`
	DeviceID               string     `gorm:"column:device_id;size:255" json:"device_id"`
	IPAddress              string     `gorm:"column:ip_address;size:255" json:"ip_address"`
	EncryptionType         string     `gorm:"column:encryption_type;size:50;default:sha1" json:"encryption_type"`
	CardType               string     `gorm:"column:card_type;size:20;default:time" json:"card_type"`
	TotalCount             int        `gorm:"column:total_count;default:0" json:"total_count"`
	RemainingCount         int        `gorm:"column:remaining_count;default:0" json:"remaining_count"`
	CreatorType            string     `gorm:"column:creator_type;size:20;default:admin" json:"creator_type"`
	CreatorID              uint       `gorm:"column:creator_id;default:0" json:"creator_id"`
	CreatorName            string     `gorm:"column:creator_name;size:100" json:"creator_name"`
	APIKeyID               *uint      `gorm:"column:api_key_id;index" json:"api_key_id"`
	MachineCode            string     `gorm:"column:machine_code;size:255;index" json:"machine_code"`
	StackTimeIfSameMachine bool       `gorm:"column:stack_time_if_same_machine;default:false" json:"stack_time_if_same_machine"`
	AllowSelfUnbind        bool       `gorm:"column:allow_self_unbind;default:false" json:"allow_self_unbind"`
	MergedIntoCardID       *uint      `gorm:"column:merged_into_card_id" json:"merged_into_card_id"`
}

func (Card) TableName() string { return "cards" }

type CardCipher struct {
	ID         uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	CardHash   string     `gorm:"column:card_hash;size:255;uniqueIndex;not null" json:"cardHash"`
	CipherData string     `gorm:"column:cipher_data;type:text;not null" json:"cipherData"`
	SignData   string     `gorm:"column:sign_data;type:text;not null" json:"signData"`
	Salt       string     `gorm:"column:salt;size:64" json:"salt"`
	IV         string     `gorm:"column:iv;size:64" json:"iv"`
	CreateTime *time.Time `gorm:"column:create_time" json:"createTime"`
}

func (CardCipher) TableName() string { return "card_cipher" }

type CardStatus struct {
	ID          uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	CardHash    string     `gorm:"column:card_hash;size:255;uniqueIndex;not null" json:"cardHash"`
	RemainCount int        `gorm:"column:remain_count;default:0" json:"remainCount"`
	TotalCount  int        `gorm:"column:total_count;default:0" json:"totalCount"`
	ExpireTime  *time.Time `gorm:"column:expire_time" json:"expireTime"`
	LastUseTime *time.Time `gorm:"column:last_use_time" json:"lastUseTime"`
	IsValid     int        `gorm:"column:is_valid;default:1" json:"isValid"`
}

func (CardStatus) TableName() string { return "card_status" }

type CardPricing struct {
	ID          uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	Type        string     `gorm:"column:type;size:20;not null" json:"type"`
	Value       int        `gorm:"column:value;not null" json:"value"`
	Price       float64    `gorm:"column:price;type:decimal(10,2);not null" json:"price"`
	Description string     `gorm:"column:description;size:255" json:"description"`
	CreateTime  *time.Time `gorm:"column:create_time" json:"createTime"`
	UpdateTime  *time.Time `gorm:"column:update_time" json:"updateTime"`
}

func (CardPricing) TableName() string { return "card_pricing" }

type Order struct {
	ID            uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	OrderNo       string     `gorm:"column:order_no;size:32;uniqueIndex;not null" json:"order_id"`
	UserID        uint       `gorm:"column:user_id;index" json:"user_id"`
	Username      string     `gorm:"column:username;size:100" json:"username"`
	CardType      string     `gorm:"column:card_type;size:20" json:"card_type"`
	CardSpec      string     `gorm:"column:card_spec;size:100" json:"card_spec"`
	Quantity      int        `gorm:"column:quantity;default:1" json:"quantity"`
	UnitPrice     float64    `gorm:"column:unit_price;type:decimal(10,2)" json:"unit_price"`
	TotalPrice    float64    `gorm:"column:total_price;type:decimal(10,2)" json:"total_price"`
	Status        string     `gorm:"column:status;size:20;default:pending" json:"status"`
	PaymentMethod string     `gorm:"column:payment_method;size:30;default:wechat" json:"payment_method"`
	CreateTime    *time.Time `gorm:"column:create_time" json:"purchase_time"`
	UpdateTime    *time.Time `gorm:"column:update_time" json:"updateTime"`
	PayTime       *time.Time `gorm:"column:pay_time" json:"payTime"`
	CardKeys      string     `gorm:"column:card_keys;type:text" json:"card_keys"`
}

func (Order) TableName() string { return "orders" }

type Setting struct {
	ID    uint   `gorm:"primaryKey;autoIncrement" json:"id"`
	Name  string `gorm:"column:name;size:100;uniqueIndex;not null" json:"name"`
	Value string `gorm:"column:value;type:text" json:"value"`
}

func (Setting) TableName() string { return "settings" }

type Feature struct {
	ID          uint   `gorm:"primaryKey;autoIncrement" json:"id"`
	Icon        string `gorm:"column:icon;size:100" json:"icon"`
	Title       string `gorm:"column:title;size:100" json:"title"`
	Description string `gorm:"column:description;type:text" json:"description"`
	SortOrder   int    `gorm:"column:sort_order;default:0" json:"sortOrder"`
	Status      int    `gorm:"column:status;default:1" json:"status"`
}

func (Feature) TableName() string { return "features" }

type Slide struct {
	ID          uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	Title       string     `gorm:"column:title;size:200" json:"title"`
	Description string     `gorm:"column:description;type:text" json:"description"`
	ImageURL    string     `gorm:"column:image_url;size:500" json:"imageUrl"`
	SortOrder   int        `gorm:"column:sort_order;default:0" json:"sortOrder"`
	Status      int        `gorm:"column:status;default:1" json:"status"`
	CreateTime  *time.Time `gorm:"column:create_time" json:"createTime"`
}

func (Slide) TableName() string { return "slides" }

type SocialUser struct {
	ID         uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID     uint      `gorm:"column:user_id;index" json:"userId"`
	SocialUID  string    `gorm:"column:social_uid;size:100;uniqueIndex:uk_social" json:"socialUid"`
	SocialType string    `gorm:"column:social_type;size:20;uniqueIndex:uk_social" json:"socialType"`
	CreateTime time.Time `gorm:"column:create_time" json:"createTime"`
}

func (SocialUser) TableName() string { return "social_users" }

type VerificationCode struct {
	ID         uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Email      string    `gorm:"column:email;size:100;index" json:"email"`
	Code       string    `gorm:"column:code;size:10;index" json:"code"`
	Type       string    `gorm:"column:type;size:20;default:register" json:"type"`
	ExpireTime time.Time `gorm:"column:expire_time;not null" json:"expireTime"`
	CreateTime time.Time `gorm:"column:create_time" json:"createTime"`
}

func (VerificationCode) TableName() string { return "verification_codes" }

type UserSession struct {
	ID           uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID       uint       `gorm:"column:user_id;index" json:"userId"`
	SessionToken string     `gorm:"column:session_token;size:128;uniqueIndex" json:"sessionToken"`
	DeviceInfo   string     `gorm:"column:device_info;size:255" json:"deviceInfo"`
	IPAddress    string     `gorm:"column:ip_address;size:50" json:"ipAddress"`
	UserAgent    string     `gorm:"column:user_agent;type:text" json:"userAgent"`
	ExpiresAt    time.Time  `gorm:"column:expires_at;index" json:"expiresAt"`
	CreateTime   *time.Time `gorm:"column:create_time" json:"createTime"`
	LastActivity *time.Time `gorm:"column:last_activity" json:"lastActivity"`
}

func (UserSession) TableName() string { return "user_sessions" }

type OperationLog struct {
	ID               uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	AdminID          uint      `gorm:"column:admin_id;index" json:"adminId"`
	AdminUsername    string    `gorm:"column:admin_username;size:50" json:"adminUsername"`
	OperationType    string    `gorm:"column:operation_type;size:30;index" json:"operationType"`
	OperationContent string    `gorm:"column:operation_content;type:text" json:"operationContent"`
	IPAddress        string    `gorm:"column:ip_address;size:50" json:"ipAddress"`
	CreateTime       time.Time `gorm:"column:create_time;index" json:"createTime"`
}

func (OperationLog) TableName() string { return "operation_logs" }

type MaintenanceSettings struct {
	ID              uint   `gorm:"primaryKey;autoIncrement" json:"id"`
	Enabled         bool   `gorm:"column:enabled;default:false" json:"enabled"`
	Content         string `gorm:"column:content;type:text" json:"content"`
	MaintenanceTime string `gorm:"column:maintenance_time;size:255" json:"maintenanceTime"`
	StartTime       string `gorm:"column:start_time;size:255" json:"startTime"`
	EmailSubject    string `gorm:"column:email_subject;size:255" json:"emailSubject"`
	EmailTemplate   string `gorm:"column:email_template;type:text" json:"emailTemplate"`
}

func (MaintenanceSettings) TableName() string { return "system_maintenance" }

type ApiKeyMachineSpecRedemption struct {
	ID          uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	APIKeyID    uint      `gorm:"column:api_key_id;not null;uniqueIndex:uk_api_mc_spec" json:"apiKeyId"`
	MachineCode string    `gorm:"column:machine_code;size:255;not null;uniqueIndex:uk_api_mc_spec" json:"machineCode"`
	SpecKey     string    `gorm:"column:spec_key;size:128;not null;uniqueIndex:uk_api_mc_spec" json:"specKey"`
	CreateTime  time.Time `gorm:"column:create_time" json:"createTime"`
}

func (ApiKeyMachineSpecRedemption) TableName() string { return "api_key_machine_spec_redemption" }

// Plugin is a registered extension. Hook events: card.created, card.used,
// order.completed, user.registered, payment.notify, maintenance.start.
type Plugin struct {
	ID          uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	Name        string     `gorm:"column:name;size:100;uniqueIndex;not null" json:"name"`
	Version     string     `gorm:"column:version;size:30" json:"version"`
	Description string     `gorm:"column:description;type:text" json:"description"`
	Author      string     `gorm:"column:author;size:100" json:"author"`
	EntryURL    string     `gorm:"column:entry_url;size:500" json:"entryUrl"`
	HookEvents  string     `gorm:"column:hook_events;size:500" json:"hookEvents"`
	Config      string     `gorm:"column:config;type:text" json:"config"`
	Status      int        `gorm:"column:status;default:1" json:"status"`
	CreateTime  *time.Time `gorm:"column:create_time" json:"createTime"`
	UpdateTime  *time.Time `gorm:"column:update_time" json:"updateTime"`
}

func (Plugin) TableName() string { return "plugins" }

// BlockchainBlock is a SHA-256 linked audit block for tamper-evident issuance logs.
type BlockchainBlock struct {
	ID        uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Height    int64     `gorm:"column:height;uniqueIndex;not null" json:"height"`
	PrevHash  string    `gorm:"column:prev_hash;size:64" json:"prevHash"`
	Hash      string    `gorm:"column:hash;size:64;index" json:"hash"`
	Data      string    `gorm:"column:data;type:text" json:"data"`
	DataHash  string    `gorm:"column:data_hash;size:64" json:"dataHash"`
	CreatedAt time.Time `gorm:"column:created_at;index" json:"createdAt"`
}

func (BlockchainBlock) TableName() string { return "blockchain_blocks" }

// Tenant enables enterprise multi-tenant deployments.
type Tenant struct {
	ID         uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	Name       string     `gorm:"column:name;size:100;not null" json:"name"`
	Code       string     `gorm:"column:code;size:50;uniqueIndex;not null" json:"code"`
	Plan       string     `gorm:"column:plan;size:30;default:standard" json:"plan"`
	Status     int        `gorm:"column:status;default:1" json:"status"`
	CreateTime *time.Time `gorm:"column:create_time" json:"createTime"`
}

func (Tenant) TableName() string { return "tenants" }

// OAuthClient is an open-platform machine client (client-credentials grant).
type OAuthClient struct {
	ID           uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	ClientID     string     `gorm:"column:client_id;size:64;uniqueIndex;not null" json:"clientId"`
	ClientSecret string     `gorm:"column:client_secret;size:128;not null" json:"clientSecret"`
	Name         string     `gorm:"column:name;size:100" json:"name"`
	Scopes       string     `gorm:"column:scopes;size:500" json:"scopes"`
	RedirectURIs string     `gorm:"column:redirect_uris;type:text" json:"redirectUris"`
	Status       int        `gorm:"column:status;default:1" json:"status"`
	CreateTime   *time.Time `gorm:"column:create_time" json:"createTime"`
}

func (OAuthClient) TableName() string { return "oauth_clients" }

// ApiRequestLog powers advanced analytics and enterprise audit.
type ApiRequestLog struct {
	ID         uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	APIKeyID   uint      `gorm:"column:api_key_id;index" json:"apiKeyId"`
	Path       string    `gorm:"column:path;size:255" json:"path"`
	Method     string    `gorm:"column:method;size:10" json:"method"`
	StatusCode int       `gorm:"column:status_code" json:"statusCode"`
	DurationMS int64     `gorm:"column:duration_ms" json:"durationMs"`
	IPAddress  string    `gorm:"column:ip_address;size:50" json:"ipAddress"`
	CreatedAt  time.Time `gorm:"column:created_at;index" json:"createdAt"`
}

func (ApiRequestLog) TableName() string { return "api_request_logs" }

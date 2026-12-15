package service

import (
	"crypto/tls"
	"fmt"
	"log"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"time"
)

// EmailService sends transactional email through the SMTP settings stored in
// the settings table, mirroring EmailService.java.
type EmailService struct{ Core *Core }

type smtpConfig struct {
	Host, Port, Email, Password, Sender string
	SSL                                 bool
}

func (e *EmailService) config(overrides map[string]string) smtpConfig {
	settings := &SettingsService{Core: e.Core}
	get := func(key, def string) string {
		if overrides != nil {
			if v, ok := overrides[key]; ok && v != "" {
				return v
			}
		}
		return settings.Get(key, def)
	}
	port := get("smtp_port", "587")
	return smtpConfig{
		Host: get("smtp_server", ""), Port: port, Email: get("smtp_email", ""),
		Password: get("smtp_password", ""), Sender: get("sender_name", "XXG卡密系统"),
		SSL: get("smtp_ssl", "true") == "true",
	}
}

// Send sends an HTML email. When SMTP is not configured it logs and returns
// nil so development installations never block registration flows.
func (e *EmailService) Send(to, subject, htmlBody string) error {
	return e.sendWithConfig(nil, to, subject, htmlBody)
}

func (e *EmailService) SendWithOverrides(overrides map[string]string, to, subject, htmlBody string) error {
	return e.sendWithConfig(overrides, to, subject, htmlBody)
}

func (e *EmailService) sendWithConfig(overrides map[string]string, to, subject, htmlBody string) error {
	cfg := e.config(overrides)
	if overrides != nil && (cfg.Host == "" || cfg.Email == "" || cfg.Password == "") {
		return fmt.Errorf("SMTP 配置不完整（服务器/邮箱/密码）")
	}
	if cfg.Host == "" || cfg.Email == "" || cfg.Password == "" {
		log.Printf("[email] SMTP not configured (host/email/password missing), skip sending %q to %s", subject, to)
		return nil
	}
	header := fmt.Sprintf("From: %s <%s>\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/html; charset=UTF-8\r\nDate: %s\r\n\r\n",
		mime.QEncoding.Encode("utf-8", cfg.Sender), cfg.Email, to, mime.QEncoding.Encode("utf-8", subject), time.Now().Format(time.RFC1123Z))
	msg := []byte(header + htmlBody)

	addr := net.JoinHostPort(cfg.Host, cfg.Port)
	auth := smtp.PlainAuth("", cfg.Email, cfg.Password, cfg.Host)
	if cfg.SSL || cfg.Port == "465" {
		conn, err := tls.Dial("tcp", addr, &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12})
		if err != nil {
			return err
		}
		client, err := smtp.NewClient(conn, cfg.Host)
		if err != nil {
			return err
		}
		defer client.Close()
		if err := client.Auth(auth); err != nil {
			return err
		}
		if err := client.Mail(cfg.Email); err != nil {
			return err
		}
		if err := client.Rcpt(to); err != nil {
			return err
		}
		w, err := client.Data()
		if err != nil {
			return err
		}
		if _, err := w.Write(msg); err != nil {
			return err
		}
		if err := w.Close(); err != nil {
			return err
		}
		return client.Quit()
	}
	return smtp.SendMail(addr, auth, cfg.Email, []string{to}, msg)
}

func (e *EmailService) SendVerificationEmail(to, code, codeType string) error {
	title := "注册验证码"
	switch codeType {
	case "reset_password":
		title = "重置密码验证码"
	case "totp_recovery":
		title = "安全验证码"
	}
	body := fmt.Sprintf(`<div style="max-width:560px;margin:0 auto;font-family:Arial,'Microsoft YaHei',sans-serif">
<h2 style="color:#409eff">%s - XXG卡密系统</h2>
<p>您好！</p><p>您的验证码是：</p>
<div style="font-size:32px;font-weight:bold;letter-spacing:8px;color:#409eff;padding:16px 24px;background:#f5f7fa;border-radius:8px;text-align:center">%s</div>
<p>验证码 5 分钟内有效，请勿泄露给任何人。</p>
<p style="color:#909399;font-size:13px">如果这不是您的操作，请忽略此邮件。</p></div>`, title, code)
	return e.Send(to, title+" - XXG卡密系统", body)
}

func (e *EmailService) SendTestEmail(to string, overrides map[string]string) error {
	return e.SendWithOverrides(overrides, to, "测试邮件 - XXG卡密系统",
		`<p>这是一封测试邮件，说明您的 SMTP 配置正确。</p><p>XXG卡密系统</p>`)
}

func (e *EmailService) SendRegistrationSuccess(to string) {
	settings := &SettingsService{Core: e.Core}
	if settings.Get("notify_user_reg", "true") != "true" {
		return
	}
	content := settings.Get("tpl_user_reg", "欢迎注册XXG卡密系统！您的账户已成功创建。")
	body := fmt.Sprintf(`<div style="max-width:560px;margin:0 auto;font-family:Arial,'Microsoft YaHei',sans-serif"><h2 style="color:#409eff">欢迎加入 %s</h2><p>%s</p></div>`,
		settings.Get("sender_name", "XXG卡密系统"), strings.ReplaceAll(content, "\n", "<br>"))
	_ = e.Send(to, "注册成功 - "+settings.Get("sender_name", "XXG卡密系统"), body)
}

func (e *EmailService) SendOrderNotification(to, orderNo string) {
	settings := &SettingsService{Core: e.Core}
	if settings.Get("notify_order_create", "true") != "true" {
		return
	}
	content := strings.ReplaceAll(settings.Get("tpl_order_notify", "您的订单已创建成功，订单号：{orderNumber}，请及时查看。"), "{orderNumber}", orderNo)
	_ = e.Send(to, "订单通知 - "+settings.Get("sender_name", "XXG卡密系统"), "<p>"+content+"</p>")
}

func (e *EmailService) SendCardUsedNotification(to, cardKey, usageTime string) {
	settings := &SettingsService{Core: e.Core}
	if settings.Get("notify_key_used", "false") != "true" {
		return
	}
	body := fmt.Sprintf("<p>您的卡密 %s 已于 %s 被使用。</p>", cardKey, usageTime)
	_ = e.Send(to, "卡密使用通知 - "+settings.Get("sender_name", "XXG卡密系统"), body)
}

func (e *EmailService) SendMaintenanceEmail(to, subject, content string) {
	if subject == "" {
		subject = "系统维护通知"
	}
	body := fmt.Sprintf(`<div style="max-width:560px;margin:0 auto;font-family:Arial,'Microsoft YaHei',sans-serif"><h2 style="color:#e6a23c">系统维护通知</h2><p>%s</p></div>`, strings.ReplaceAll(content, "\n", "<br>"))
	_ = e.Send(to, subject, body)
}

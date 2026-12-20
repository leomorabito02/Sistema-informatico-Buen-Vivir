package templates

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"regexp"
	"strings"
	"time"
)

//go:embed email/*.html
var emailTemplatesFS embed.FS

//go:embed email/logo.png
var embeddedLogoPNG []byte

type EmailTemplateID string

const (
	TemplateEmailVerification EmailTemplateID = "email_verification"
	TemplateAccountApproved   EmailTemplateID = "account_approved"
	TemplateTwoFactorCode     EmailTemplateID = "two_factor_code"
	TemplatePasswordRecovery  EmailTemplateID = "password_recovery"
	TemplateEmailChange       EmailTemplateID = "email_change"
	TemplateGeneralAlert      EmailTemplateID = "general_alert"
)

type EmailVerificationData struct {
	RecipientName string
	ActionURL     string
	ExpiryMinutes int
	Year          int
}

type AccountApprovedData struct {
	RecipientName string
	ActionURL     string
	Year          int
}

type TwoFactorCodeData struct {
	RecipientName string
	Code          string
	ExpiryMinutes int
	Year          int
}

type PasswordRecoveryData struct {
	RecipientName string
	ActionURL     string
	ExpiryMinutes int
	Year          int
}

type EmailChangeData struct {
	RecipientName string
	NewEmail      string
	ActionURL     string
	Year          int
}

type GeneralAlertData struct {
	RecipientName string
	Title         string
	Message       string
	Details       string
	ActionURL     string
	ActionText    string
	Category      string
	IsCritical    bool
	Year          int
}

type TemplateEngine interface {
	RenderEmail(templateID EmailTemplateID, data any) (string, error)
}

type templateEngine struct {
	tmpl *template.Template
}

func NewTemplateEngine() (TemplateEngine, error) {
	parsed, err := template.New("").Funcs(funcionesMarca).ParseFS(emailTemplatesFS, "email/*.html")
	if err != nil {
		return nil, fmt.Errorf("failed to parse embedded email templates: %w", err)
	}
	return &templateEngine{tmpl: parsed}, nil
}

func (e *templateEngine) RenderEmail(templateID EmailTemplateID, data any) (string, error) {
	filename := string(templateID) + ".html"
	t := e.tmpl.Lookup(filename)
	if t == nil {
		return "", fmt.Errorf("email template %q not found", templateID)
	}

	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("failed to render template %q: %w", templateID, err)
	}

	return buf.String(), nil
}

func CurrentYear() int {
	return time.Now().Year()
}

const (
	// LogoContentID is the MIME Content-ID used for the inline embedded logo attachment.
	LogoContentID = "buenvivir-logo"
	// LogoCID is the static cid: URI referenced by email templates.
	LogoCID = "cid:" + LogoContentID
)

// LogoURL returns the static inline Content-ID URI for the embedded institutional logo.
func LogoURL() string {
	return LogoCID
}

// EmbeddedLogoPNG returns the compiled-in PNG bytes of the institutional logo.
func EmbeddedLogoPNG() []byte {
	return embeddedLogoPNG
}

// encabezadoMarca son los datos del parcial bv_encabezado.
type encabezadoMarca struct {
	Color     string
	Subtitulo string
}

const (
	labelLaborIntegration = "Inserción laboral"
	labelHumanPromotion   = "Promoción humana"
)

var categoryLabelsES = map[string]string{
	"security":          "Seguridad",
	"auth":              "Seguridad",
	"education":         "Educación",
	"educacion":         "Educación",
	"labor":             labelLaborIntegration,
	"labor-integration": labelLaborIntegration,
	"labor_integration": labelLaborIntegration,
	"insercion_laboral": labelLaborIntegration,
	"insercion-laboral": labelLaborIntegration,
	"campaigns":         "Campañas",
	"campanas":          "Campañas",
	"human_promotion":   labelHumanPromotion,
	"human-promotion":   labelHumanPromotion,
	"promocion_humana":  labelHumanPromotion,
	"promocion-humana":  labelHumanPromotion,
	"calendar":          "Calendario",
	"calendario":        "Calendario",
	"system":            "Sistema",
	"sistema":           "Sistema",
	"contact":           "Contacto",
	"contacto":          "Contacto",
}

// CategoryLabel maps internal category or source service identifiers to Spanish display labels.
func CategoryLabel(category string) string {
	trimmed := strings.TrimSpace(category)
	if trimmed == "" {
		return ""
	}
	if label, ok := categoryLabelsES[strings.ToLower(trimmed)]; ok {
		return label
	}
	return trimmed
}

var hexColorRE = regexp.MustCompile(`^#[0-9a-fA-F]{3}(?:[0-9a-fA-F]{3})?$`)

func safeHexColor(color string) string {
	trimmed := strings.TrimSpace(color)
	if hexColorRE.MatchString(trimmed) {
		return trimmed
	}
	return "#485839"
}

var funcionesMarca = template.FuncMap{
	"logoURL": func() template.URL {
		return template.URL(LogoCID)
	},
	"marca": func(color, subtitulo string) encabezadoMarca {
		return encabezadoMarca{Color: safeHexColor(color), Subtitulo: subtitulo}
	},
	"marcaStyle": func(color string) template.HTMLAttr {
		return template.HTMLAttr(fmt.Sprintf(`style="background-color: %s; padding: 24px 32px; text-align: center;"`, safeHexColor(color)))
	},
	"categoryLabel": CategoryLabel,
}

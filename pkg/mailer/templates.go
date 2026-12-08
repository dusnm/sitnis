package mailer

import (
	"bytes"
	"embed"
	"fmt"
	"html"
	htmltemplate "html/template"
	"io"
	"io/fs"
	"net/url"
	"os"
	"reflect"
	"strings"
	texttemplate "text/template"
	"time"
	"unicode/utf8"

	"sitnis/pkg/models"
)

//go:embed templates
var embedded embed.FS

// devDir is where NewRenderer(true) reads the templates: relative to the
// repository root, the working directory in development.
const devDir = "pkg/mailer/templates"

// textWidth is how long a plain-text line may get before it's wrapped.
const textWidth = 78

// Renderer renders the emails and the unsubscribe pages from the embedded
// templates (from disk in development, so edits show without a rebuild).
type Renderer struct {
	fsys fs.FS
	// reload parses fsys again on every render.
	reload bool
	set    *templateSet
}

// templateSet is every template, parsed: per email kind a layout with the
// kind's blocks in both formats, and per state an unsubscribe page.
type templateSet struct {
	html  map[models.EmailKind]*htmltemplate.Template
	text  map[models.EmailKind]*texttemplate.Template
	pages map[PageState]*htmltemplate.Template
}

// dataTypes is the data each kind renders.
var dataTypes = map[models.EmailKind]reflect.Type{
	models.EmailVerify:          reflect.TypeFor[*VerifyData](),
	models.EmailReset:           reflect.TypeFor[*ResetData](),
	models.EmailChangeConfirm:   reflect.TypeFor[*ChangeConfirmData](),
	models.EmailChangeNotice:    reflect.TypeFor[*ChangeNoticeData](),
	models.EmailPasswordChanged: reflect.TypeFor[*PasswordChangedData](),
	models.EmailReport:          reflect.TypeFor[*ReportData](),
	models.EmailSecurity:        reflect.TypeFor[*SecurityData](),
	models.EmailHousehold:       reflect.TypeFor[*HouseholdData](),
	models.EmailAccountDeleted:  reflect.TypeFor[*AccountDeletedData](),
	models.EmailDataExport:      reflect.TypeFor[*DataExportData](),
}

// pageStates lists the unsubscribe pages.
var pageStates = []PageState{PageConfirm, PageUnsubscribed, PageResubscribed, PageNotFound}

// NewRenderer parses the templates. dev reads them from pkg/mailer/templates
// on every render when the working directory is the repository's root;
// elsewhere (tests of other packages, a binary run from another directory)
// it uses the embedded ones.
func NewRenderer(dev bool) (*Renderer, error) {
	if info, err := os.Stat(devDir); dev && err == nil && info.IsDir() {
		return newRenderer(os.DirFS(devDir), true)
	}

	sub, err := fs.Sub(embedded, "templates")
	if err != nil {
		return nil, err
	}

	return newRenderer(sub, false)
}

// newRenderer parses the templates in fsys once, so a broken one fails at
// startup; reload parses them again on every render.
func newRenderer(fsys fs.FS, reload bool) (*Renderer, error) {
	set, err := parseTemplates(fsys)
	if err != nil {
		return nil, err
	}

	return &Renderer{fsys: fsys, reload: reload, set: set}, nil
}

// templates returns the parsed templates, parsing them again in
// development.
func (r *Renderer) templates() (*templateSet, error) {
	if !r.reload {
		return r.set, nil
	}

	return parseTemplates(r.fsys)
}

// Render renders one email. data must be the kind's *Data struct (e.g.
// *VerifyData for models.EmailVerify) with Common filled in.
func (r *Renderer) Render(kind models.EmailKind, data Data) (Rendered, error) {
	if err := checkData(kind, data); err != nil {
		return Rendered{}, err
	}

	set, err := r.templates()
	if err != nil {
		return Rendered{}, err
	}

	var subject, text, body bytes.Buffer
	if err := set.text[kind].ExecuteTemplate(&subject, "subject", data); err != nil {
		return Rendered{}, fmt.Errorf("mailer: %s subject: %w", kind, err)
	}
	if err := set.text[kind].Execute(&text, data); err != nil {
		return Rendered{}, fmt.Errorf("mailer: %s text: %w", kind, err)
	}
	if err := set.html[kind].Execute(&body, data); err != nil {
		return Rendered{}, fmt.Errorf("mailer: %s html: %w", kind, err)
	}

	out := Rendered{
		Subject: oneLine(subject.String()), Text: tidyText(text.String()), HTML: body.String(),
		UnsubscribeURL: data.Base().UnsubscribeURL,
	}
	if out.Subject == "" {
		return Rendered{}, fmt.Errorf("mailer: %s: empty subject", kind)
	}

	return out, nil
}

// Page writes an unsubscribe page (a whole HTML document).
func (r *Renderer) Page(w io.Writer, data PageData) error {
	set, err := r.templates()
	if err != nil {
		return err
	}

	t, ok := set.pages[data.State]
	if !ok {
		return fmt.Errorf("mailer: unknown page state %q", data.State)
	}

	return t.Execute(w, data)
}

// checkData makes sure data is the kind's struct and its event is known.
func checkData(kind models.EmailKind, data Data) error {
	want, ok := dataTypes[kind]
	if !ok {
		return fmt.Errorf("mailer: unknown email kind %q", kind)
	}
	if data == nil || reflect.TypeOf(data) != want {
		return fmt.Errorf("mailer: %s email needs %v data, got %T", kind, want, data)
	}
	if reflect.ValueOf(data).IsNil() {
		return fmt.Errorf("mailer: %s email got nil %T", kind, data)
	}

	switch d := data.(type) {
	case *SecurityData:
		switch d.Event {
		case SecurityNewSignIn, SecurityPasswordChanged, SecurityTOTPEnabled, SecurityTOTPDisabled:
		default:
			return fmt.Errorf("mailer: unknown security event %q", d.Event)
		}
	case *HouseholdData:
		switch d.Event {
		case HouseholdMemberJoined, HouseholdRemoved:
		default:
			return fmt.Errorf("mailer: unknown household event %q", d.Event)
		}
	}

	return nil
}

// parseTemplates parses every email kind in both formats and every page.
func parseTemplates(fsys fs.FS) (*templateSet, error) {
	set := &templateSet{
		html:  map[models.EmailKind]*htmltemplate.Template{},
		text:  map[models.EmailKind]*texttemplate.Template{},
		pages: map[PageState]*htmltemplate.Template{},
	}

	for _, kind := range models.EmailKinds {
		h, err := htmltemplate.New("layout.html.tmpl").Option("missingkey=error").Funcs(htmlFuncs).
			ParseFS(fsys, "layout.html.tmpl", string(kind)+".html.tmpl")
		if err != nil {
			return nil, fmt.Errorf("mailer: %s html template: %w", kind, err)
		}

		t, err := texttemplate.New("layout.txt.tmpl").Option("missingkey=error").Funcs(textFuncs).
			ParseFS(fsys, "layout.txt.tmpl", string(kind)+".txt.tmpl")
		if err != nil {
			return nil, fmt.Errorf("mailer: %s text template: %w", kind, err)
		}

		set.html[kind], set.text[kind] = h, t
	}

	for _, state := range pageStates {
		p, err := htmltemplate.New("layout.html.tmpl").Option("missingkey=error").Funcs(htmlFuncs).
			ParseFS(fsys, "pages/layout.html.tmpl", "pages/"+string(state)+".html.tmpl")
		if err != nil {
			return nil, fmt.Errorf("mailer: %s page template: %w", state, err)
		}

		set.pages[state] = p
	}

	return set, nil
}

// The app's colors (ui/src/app.css), light. Dark ones live in the
// layouts' <style>, which not every client applies.
const (
	colorBg      = "#f6f7f5"
	colorSurface = "#ffffff"
	colorText    = "#1c211e"
	colorMuted   = "#66706a"
	colorBorder  = "#e2e6e1"
	colorAccent  = "#007a72"
	colorOnBtn   = "#ffffff"
)

// The font stacks: the app's fonts where installed, else the system's.
const (
	fontSans = "'IBM Plex Sans', -apple-system, 'Segoe UI', Roboto, Helvetica, Arial, sans-serif"
	fontMono = "'IBM Plex Mono', ui-monospace, Menlo, Consolas, monospace"
)

// styles are the inline styles the HTML templates use by name ({{style
// "p"}}), since many clients ignore <style>.
var styles = map[string]string{
	"body":      "margin:0;padding:0;width:100%;background-color:" + colorBg + ";-webkit-text-size-adjust:100%;",
	"outer":     "width:100%;background-color:" + colorBg + ";",
	"outerCell": "padding:32px 12px;",
	"container": "width:100%;max-width:600px;",
	"brand":     "padding:0 8px 16px;",
	"logoCell":  "padding:0 10px 0 0;",
	"logo":      "display:block;width:32px;height:32px;border:0;outline:none;text-decoration:none;",
	"wordmark":  "padding:0;font-family:" + fontSans + ";font-size:24px;line-height:1.2;font-weight:700;letter-spacing:-0.01em;color:" + colorAccent + ";",
	"card":      "padding:32px;background-color:" + colorSurface + ";border:1px solid " + colorBorder + ";border-radius:12px;",
	"h1":        "margin:0 0 16px;font-family:" + fontSans + ";font-size:22px;line-height:1.3;font-weight:600;color:" + colorText + ";",
	"p":         "margin:0 0 16px;font-family:" + fontSans + ";font-size:16px;line-height:1.55;color:" + colorText + ";",
	"small":     "margin:0 0 12px;font-family:" + fontSans + ";font-size:14px;line-height:1.5;color:" + colorMuted + ";",
	"link":      "color:" + colorAccent + ";text-decoration:underline;",
	"rawLink":   "color:" + colorAccent + ";text-decoration:underline;word-break:break-all;",
	"strong":    "font-weight:600;color:" + colorText + ";",
	"label":     "margin:0 0 4px;font-family:" + fontSans + ";font-size:14px;line-height:1.4;color:" + colorMuted + ";",
	"amount":    "margin:0 0 20px;font-family:" + fontMono + ";font-size:28px;line-height:1.25;font-weight:600;color:" + colorText + ";",
	"factLabel": "padding:6px 16px 6px 0;font-family:" + fontSans + ";font-size:14px;line-height:1.4;color:" + colorMuted + ";vertical-align:top;white-space:nowrap;",
	"factValue": "padding:6px 0;font-family:" + fontSans + ";font-size:15px;line-height:1.4;color:" + colorText + ";vertical-align:top;",
	"facts":     "margin:0 0 20px;border-collapse:collapse;",
	"box":       "padding:14px 16px;background-color:" + colorBg + ";border:1px solid " + colorBorder + ";border-radius:12px;",
	"boxText":   "margin:0;font-family:" + fontSans + ";font-size:15px;line-height:1.5;color:" + colorText + ";",
	"spacer":    "height:20px;line-height:20px;font-size:1px;",
	"btnWrap":   "margin:8px 0 20px;",
	"btnCell":   "border-radius:12px;background-color:" + colorAccent + ";",
	"btn":       "display:inline-block;padding:14px 28px;font-family:" + fontSans + ";font-size:16px;line-height:1.2;font-weight:600;color:" + colorOnBtn + ";text-decoration:none;border-radius:12px;",
	"footer":    "padding:24px 8px 0;font-family:" + fontSans + ";font-size:13px;line-height:1.55;color:" + colorMuted + ";",
	"footerP":   "margin:0 0 8px;font-family:" + fontSans + ";font-size:13px;line-height:1.55;color:" + colorMuted + ";",
	"footLink":  "color:" + colorMuted + ";text-decoration:underline;",
	"preheader": "display:none;max-height:0;max-width:0;overflow:hidden;mso-hide:all;font-size:1px;line-height:1px;color:" + colorBg + ";opacity:0;",
}

// colors are the colors the HTML templates use in attributes such as
// bgcolor ({{color "accent"}}).
var colors = map[string]string{
	"bg": colorBg, "surface": colorSurface, "text": colorText, "muted": colorMuted,
	"border": colorBorder, "accent": colorAccent,
}

// htmlFuncs are the HTML templates' functions.
var htmlFuncs = htmltemplate.FuncMap{
	"when":      when,
	"host":      host,
	"style":     style,
	"color":     color,
	"button":    newButton,
	"msoButton": msoButton,
	// notMSO and endNotMSO hide what's between them from Outlook for
	// Windows; html/template would drop them as comments.
	"notMSO":    func() htmltemplate.HTML { return "<!--[if !mso]><!-->" },
	"endNotMSO": func() htmltemplate.HTML { return "<!--<![endif]-->" },
}

// textFuncs are the plain-text templates' functions.
var textFuncs = texttemplate.FuncMap{
	"when": when,
	"host": host,
}

// style returns a named inline style.
func style(name string) (htmltemplate.CSS, error) {
	s, ok := styles[name]
	if !ok {
		return "", fmt.Errorf("unknown style %q", name)
	}

	return htmltemplate.CSS(s), nil
}

// color returns a named color.
func color(name string) (string, error) {
	c, ok := colors[name]
	if !ok {
		return "", fmt.Errorf("unknown color %q", name)
	}

	return c, nil
}

// button is a call to action: {{template "button" (button .URL "…")}}.
type button struct {
	URL   string
	Label string
}

func newButton(u, label string) button { return button{URL: u, Label: label} }

// msoButton draws b as a VML rounded rectangle, for Outlook for Windows,
// which ignores padding on links; other clients skip it.
func msoButton(b button) htmltemplate.HTML {
	href := b.URL
	if !strings.HasPrefix(href, "https://") && !strings.HasPrefix(href, "http://") {
		href = "#"
	}
	width := 56 + 10*utf8.RuneCountInString(b.Label)

	return htmltemplate.HTML(fmt.Sprintf(`<!--[if mso]><v:roundrect xmlns:v="urn:schemas-microsoft-com:vml" xmlns:w="urn:schemas-microsoft-com:office:word" href="%s" style="height:48px;v-text-anchor:middle;width:%dpx;" arcsize="25%%" stroke="f" fillcolor="%s"><w:anchorlock/><center style="color:%s;font-family:'Segoe UI',Arial,sans-serif;font-size:16px;font-weight:bold;">%s</center></v:roundrect><![endif]-->`,
		html.EscapeString(href), width, colorAccent, colorOnBtn, html.EscapeString(b.Label)))
}

// belgrade is the time zone the emails tell time in.
var belgrade = loadBelgrade()

func loadBelgrade() *time.Location {
	loc, err := time.LoadLocation("Europe/Belgrade")
	if err != nil {
		return time.FixedZone("CET", 3600)
	}

	return loc
}

// when formats t the Serbian way in Belgrade time: "2. 12. 2026. u 14:05".
func when(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	t = t.In(belgrade)

	return fmt.Sprintf("%d. %d. %d. u %02d:%02d", t.Day(), t.Month(), t.Year(), t.Hour(), t.Minute())
}

// host returns a URL's host, or the URL itself when it has none.
func host(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return s
	}

	return u.Host
}

// oneLine joins s's lines and spaces into one trimmed line.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// tidyText drops trailing spaces and repeated blank lines and wraps long
// lines at textWidth, so the templates can be laid out for reading.
func tidyText(s string) string {
	var out []string
	for line := range strings.SplitSeq(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		line = strings.TrimRight(line, " \t")
		if line == "" {
			if len(out) > 0 && out[len(out)-1] != "" {
				out = append(out, "")
			}
			continue
		}
		out = append(out, wrap(line, textWidth)...)
	}

	return strings.TrimSpace(strings.Join(out, "\n")) + "\n"
}

// wrap breaks line at spaces into lines of at most width characters,
// keeping its indent; a longer word (a URL) gets a line of its own.
func wrap(line string, width int) []string {
	if utf8.RuneCountInString(line) <= width {
		return []string{line}
	}

	indent := line[:len(line)-len(strings.TrimLeft(line, " "))]
	var lines []string
	cur := indent
	for _, word := range strings.Fields(line) {
		if cur != indent && utf8.RuneCountInString(cur)+1+utf8.RuneCountInString(word) > width {
			lines = append(lines, cur)
			cur = indent
		}
		if cur != indent {
			cur += " "
		}
		cur += word
	}

	return append(lines, cur)
}

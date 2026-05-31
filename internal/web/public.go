package web

import (
	"bytes"
	"html/template"
	"net/http"
)

const PublicCacheControl = "public, max-age=300"

type navLink struct {
	Path  string
	Label string
}

type page struct {
	Path        string
	Title       string
	HTMLTitle   string
	Description string
	Home        home
	Lead        []string
	Sections    []section
	Nav         []navLink
}

type home struct {
	Command string
	Tagline string
	Hint    string
}

type section struct {
	Heading    string
	Paragraphs []string
	Items      []string
	Questions  []question
}

type question struct {
	Question string
	Answer   string
}

var primaryNav = []navLink{
	{Path: "/pricing", Label: "Pricing"},
	{Path: "/faq", Label: "FAQ"},
	{Path: "/support", Label: "Support"},
	{Path: "/privacy", Label: "Privacy"},
	{Path: "/terms", Label: "Terms"},
}

var publicPages = map[string]page{
	"/": {
		Path:        "/",
		Title:       "stamps.sh",
		HTMLTitle:   "stamps.sh - Real mail, sent like code.",
		Description: "An SSH app for sending real physical letters.",
		Home: home{
			Command: "ssh stamps.sh",
			Tagline: "Real mail, sent like code.",
			Hint:    "terminal -> paper -> mailbox",
		},
	},
	"/pricing": {
		Path:        "/pricing",
		Title:       "Pricing",
		HTMLTitle:   "Pricing - stamps.sh",
		Description: "Launch pricing for stamps.sh is still pending.",
		Lead: []string{
			"Launch pricing is still pending.",
			"The SSH app will show the exact total before you pay. That total should include the letter, postage-compatible fulfillment costs, and any service margin.",
		},
		Sections: []section{
			{
				Heading: "What to expect",
				Items: []string{
					"One-off letters, priced before payment.",
					"No subscription is planned for launch.",
					"No card is charged until you approve the final preview and price.",
					"Refund and cancellation policy still needs owner confirmation before public launch.",
				},
			},
		},
	},
	"/faq": {
		Path:        "/faq",
		Title:       "FAQ",
		HTMLTitle:   "FAQ - stamps.sh",
		Description: "Plain answers about stamps.sh.",
		Sections: []section{
			{
				Questions: []question{
					{
						Question: "What is stamps.sh?",
						Answer:   "A small SSH app for sending a real physical letter from a terminal.",
					},
					{
						Question: "How do I use it?",
						Answer:   "Run ssh stamps.sh, write the letter, preview the page, then pay through the browser link the terminal gives you.",
					},
					{
						Question: "Does it send real mail?",
						Answer:   "That is the product. During pre-launch testing, live sends may be limited. At launch, completed sends should be printed and mailed through USPS-compatible fulfillment.",
					},
					{
						Question: "Do I need a web account?",
						Answer:   "Not for the public website. The web surface is for information pages and checkout handoff; the product starts in SSH.",
					},
					{
						Question: "Can I send a batch of letters?",
						Answer:   "No. The launch product is for careful one-off letters, not campaigns or mail operations.",
					},
					{
						Question: "Where do card details go?",
						Answer:   "Payment happens in Stripe-hosted Checkout. Card numbers do not go through SSH.",
					},
					{
						Question: "What shows up on public pages?",
						Answer:   "Public pages do not show account data, order data, addresses, letter content, checkout tokens, Stripe URLs, or provider IDs.",
					},
				},
			},
		},
	},
	"/support": {
		Path:        "/support",
		Title:       "Support",
		HTMLTitle:   "Support - stamps.sh",
		Description: "How to get help with stamps.sh.",
		Lead: []string{
			"For help, email support@stamps.sh.",
			"Please do not send private letter content or full postal addresses in a support email unless support asks for a specific redacted detail.",
		},
		Sections: []section{
			{
				Heading: "Helpful details",
				Items: []string{
					"The short mail reference shown in the terminal, if you have one.",
					"The approximate time of the checkout or send.",
					"The payment or mail status text shown by the terminal.",
					"A redacted description of what went wrong.",
				},
			},
			{
				Heading: "Do not include",
				Items: []string{
					"Full letter text.",
					"Full recipient or return addresses.",
					"Raw checkout URLs, provider IDs, or payment links.",
					"Card numbers or bank details.",
				},
			},
		},
	},
	"/privacy": {
		Path:        "/privacy",
		Title:       "Privacy",
		HTMLTitle:   "Privacy - stamps.sh",
		Description: "Plain-language privacy notes for stamps.sh.",
		Lead: []string{
			"stamps.sh handles private writing, postal addresses, payment status, and mail status. The goal is to keep only what is needed to make the letter work, support it, and prove what happened.",
		},
		Sections: []section{
			{
				Heading: "Addresses and letter content",
				Paragraphs: []string{
					"Addresses and letter content are used to render, price, send, and support the letter. They are not shown on unauthenticated public pages.",
					"Ordinary application logs should not contain full addresses or letter bodies.",
				},
			},
			{
				Heading: "Payment data",
				Paragraphs: []string{
					"Card entry happens through Stripe-hosted Checkout. stamps.sh stores payment status and the references needed to connect Stripe events to a local letter, but not card numbers.",
				},
			},
			{
				Heading: "Logs",
				Paragraphs: []string{
					"Operational logs may include timestamps, status names, route names, and short customer-facing references. They should not include letter bodies, full postal addresses, checkout tokens, raw Stripe URLs, or provider IDs.",
				},
			},
			{
				Heading: "Retention",
				Paragraphs: []string{
					"Draft, letter, address, payment, and fulfillment records may be retained while the service needs them for recovery, support, receipts, abuse prevention, or legal obligations.",
					"Customer-facing archive and deletion controls are still being finalized before public launch.",
				},
			},
		},
	},
	"/terms": {
		Path:        "/terms",
		Title:       "Terms",
		HTMLTitle:   "Terms - stamps.sh",
		Description: "Draft terms for stamps.sh.",
		Lead: []string{
			"Draft terms. These need owner and legal review before public launch.",
			"This page exists so the launch surface can be reviewed honestly; it should not be treated as final legal language yet.",
		},
		Sections: []section{
			{
				Heading: "Service",
				Paragraphs: []string{
					"stamps.sh is intended for sending individual physical letters from the SSH app. The public website provides information and checkout handoff pages.",
				},
			},
			{
				Heading: "Payment and sending",
				Paragraphs: []string{
					"The app should show a final preview and price before payment. A letter should not be submitted for fulfillment until payment is confirmed and the send path is approved for live mail.",
				},
			},
			{
				Heading: "Acceptable use",
				Paragraphs: []string{
					"Do not use stamps.sh for spam, harassment, fraud, illegal material, or mail that would violate postal or fulfillment-provider rules.",
				},
			},
			{
				Heading: "Support and refunds",
				Paragraphs: []string{
					"Refund, cancellation, returned-mail, and support policies need owner confirmation before public launch.",
				},
			},
			{
				Heading: "Availability",
				Paragraphs: []string{
					"This is a small product. Availability, delivery timing, and fulfillment behavior may depend on payment processors, mail providers, and postal operations.",
				},
			},
		},
	},
}

var publicTemplate = template.Must(template.New("public").Parse(`<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta name="description" content="{{.Description}}">
  <title>{{.HTMLTitle}}</title>
  <style>
    :root {
      color-scheme: light;
      --bg: #ffffff;
      --fg: #171717;
      --muted: #555f5a;
      --line: #e5e7e6;
      --accent: #e5483e;
      --accent-dark: #b7352d;
    }

    * {
      box-sizing: border-box;
    }

    html {
      background: var(--bg);
    }

    body {
      margin: 0;
      background: var(--bg);
      color: var(--fg);
      font-family: ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
      font-size: 16px;
      line-height: 1.58;
      letter-spacing: 0;
    }

    a {
      color: var(--accent);
      text-decoration-thickness: 0.08em;
      text-underline-offset: 0.18em;
      overflow-wrap: anywhere;
    }

    .wrap {
      width: min(100%, 46rem);
      margin: 0 auto;
      padding: 1.5rem 1.5rem 3rem;
    }

    .site-header {
      display: flex;
      align-items: baseline;
      justify-content: space-between;
      gap: 1.5rem;
      padding: 0.5rem 0 4rem;
    }

    .wordmark,
    code,
    .command-copy,
    .mail-hint {
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, "Liberation Mono", monospace;
    }

    .wordmark {
      color: var(--fg);
      font-size: 1rem;
      font-weight: 700;
      text-decoration: none;
      white-space: nowrap;
    }

    nav {
      display: flex;
      flex-wrap: wrap;
      justify-content: flex-end;
      gap: 0.45rem 1rem;
      font-size: 0.95rem;
    }

    nav a {
      color: var(--muted);
      text-decoration: none;
    }

    nav a:hover,
    nav a[aria-current="page"] {
      color: var(--fg);
      text-decoration: underline;
      text-decoration-thickness: 0.08em;
      text-underline-offset: 0.18em;
    }

    main {
      min-height: 62vh;
    }

    .home {
      padding-top: clamp(2.5rem, 10vh, 6rem);
    }

    .command-copy {
      appearance: none;
      background: transparent;
      border: 0;
      color: var(--fg);
      cursor: pointer;
      display: inline-block;
      margin: 0 0 1.15rem;
      max-width: 100%;
      padding: 0;
      text-align: left;
      font-size: 2.25rem;
      line-height: 1;
      font-weight: 700;
      overflow-wrap: anywhere;
    }

    .command-copy:focus-visible {
      outline: 2px solid var(--accent-dark);
      outline-offset: 0.35rem;
    }

    .terminal-cursor {
      background: var(--fg);
      display: inline-block;
      height: 0.92em;
      line-height: 1;
      margin-left: 0.12ch;
      width: 0.64ch;
      overflow: hidden;
      padding: 0;
      transform: translateY(0.1em);
      transition: background-color 160ms ease;
      vertical-align: baseline;
    }

    .copy-affordance {
      color: var(--accent);
      display: inline-block;
      font-size: 0.36em;
      font-weight: 700;
      line-height: 1;
      margin-left: 0;
      max-width: 0;
      opacity: 0;
      overflow: hidden;
      transform: translateX(-0.35rem);
      transition: margin-left 180ms ease, max-width 180ms ease, opacity 180ms ease, transform 180ms ease;
      vertical-align: 0.2em;
      white-space: nowrap;
    }

    .command-copy:hover .terminal-cursor,
    .command-copy:focus-visible .terminal-cursor,
    .command-copy.is-copied .terminal-cursor {
      background: var(--accent);
    }

    .command-copy.is-copied .terminal-cursor {
      background: var(--accent-dark);
    }

    .command-copy:hover .copy-affordance,
    .command-copy:focus-visible .copy-affordance,
    .command-copy.is-copied .copy-affordance {
      margin-left: 0.7rem;
      max-width: 4.5rem;
      opacity: 1;
      transform: translateX(0);
    }

    h1 {
      margin: 0 0 1rem;
      font-size: 1.75rem;
      line-height: 1.2;
      font-weight: 700;
      letter-spacing: 0;
    }

    .page-title {
      margin-top: 0;
      font-size: 2rem;
    }

    h2 {
      margin: 0 0 0.75rem;
      font-size: 1rem;
      line-height: 1.3;
      font-weight: 700;
      letter-spacing: 0;
    }

    p {
      max-width: 40rem;
      margin: 0 0 1rem;
    }

    .lead {
      color: var(--muted);
      font-size: 1.05rem;
    }

    .mail-hint {
      color: var(--muted);
      margin-top: 2.6rem;
      font-size: 0.92rem;
    }

    @media (prefers-reduced-motion: reduce) {
      .terminal-cursor,
      .copy-affordance {
        transition: none;
      }
    }

    .sr-only {
      position: absolute;
      width: 1px;
      height: 1px;
      padding: 0;
      margin: -1px;
      overflow: hidden;
      clip: rect(0, 0, 0, 0);
      white-space: nowrap;
      border: 0;
    }

    section {
      border-top: 1px solid var(--line);
      margin-top: 2rem;
      padding-top: 1.5rem;
    }

    ul {
      max-width: 40rem;
      margin: 0;
      padding-left: 1.25rem;
    }

    li {
      margin: 0.42rem 0;
      padding-left: 0.1rem;
    }

    .qa {
      border-top: 1px solid var(--line);
      padding: 1.25rem 0;
    }

    .qa:first-child {
      border-top: 0;
      padding-top: 0;
    }

    .qa p {
      color: var(--muted);
      margin-bottom: 0;
    }

    @media (max-width: 640px) {
      .wrap {
        padding: 1.1rem 1rem 2.25rem;
      }

      .site-header {
        display: block;
        padding-bottom: 3rem;
      }

      nav {
        justify-content: flex-start;
        margin-top: 0.85rem;
      }

      .command-copy {
        font-size: 1.72rem;
      }

      h1,
      .page-title {
        font-size: 1.55rem;
      }
    }
  </style>
</head>
<body>
  <div class="wrap">
    <header class="site-header">
      <a class="wordmark" href="/">stamps.sh</a>
      <nav aria-label="Main navigation">
        {{$current := .Path}}{{range .Nav}}
          <a href="{{.Path}}"{{if eq .Path $current}} aria-current="page"{{end}}>{{.Label}}</a>
        {{end}}
      </nav>
    </header>

    <main>
      {{if .Home.Command}}
        <div class="home">
          <button class="command-copy" type="button" data-copy-command="{{.Home.Command}}" aria-label="Copy command: {{.Home.Command}}" aria-describedby="copy-status">
            <span>$ {{.Home.Command}}</span><span class="terminal-cursor" aria-hidden="true"></span><span class="copy-affordance" aria-hidden="true">copy</span>
          </button>
          <span id="copy-status" class="sr-only" role="status" aria-live="polite"></span>
          <h1>{{.Home.Tagline}}</h1>
          <p class="mail-hint">{{.Home.Hint}}</p>
        </div>
      {{else}}
        <h1 class="page-title">{{.Title}}</h1>
        {{range .Lead}}<p class="lead">{{.}}</p>{{end}}
        {{range .Sections}}
          <section>
            {{if .Heading}}<h2>{{.Heading}}</h2>{{end}}
            {{range .Paragraphs}}<p>{{.}}</p>{{end}}
            {{if .Items}}
              <ul>
                {{range .Items}}<li>{{.}}</li>{{end}}
              </ul>
            {{end}}
            {{if .Questions}}
              {{range .Questions}}
                <div class="qa">
                  <h2>{{.Question}}</h2>
                  <p>{{.Answer}}</p>
                </div>
              {{end}}
            {{end}}
          </section>
        {{end}}
      {{end}}
    </main>
  </div>
  <script>
    (() => {
      const button = document.querySelector("[data-copy-command]");
      const status = document.getElementById("copy-status");
      if (!button || !status) return;
      const label = button.querySelector(".copy-affordance");
      const command = button.dataset.copyCommand || "";
      const reset = () => {
        button.classList.remove("is-copied");
        if (label) label.textContent = "copy";
      };
      let resetTimer;
      const writeClipboard = async (text) => {
        if (typeof navigator !== "undefined" && navigator.clipboard && window.isSecureContext) {
          try {
            await navigator.clipboard.writeText(text);
            return;
          } catch {
            // Fall back to a selected textarea for older or stricter browsers.
          }
        }
        const field = document.createElement("textarea");
        field.value = text;
        field.setAttribute("readonly", "");
        field.style.position = "fixed";
        field.style.left = "-9999px";
        field.style.top = "0";
        document.body.appendChild(field);
        field.focus({ preventScroll: true });
        field.select();
        field.setSelectionRange(0, text.length);
        try {
          if (!document.execCommand("copy")) {
            throw new Error("copy command failed");
          }
        } finally {
          field.remove();
        }
      };
      const copyCommand = async () => {
        try {
          await writeClipboard(command);
          button.classList.add("is-copied");
          if (label) label.textContent = "copied";
          status.textContent = "Copied ssh stamps.sh";
          clearTimeout(resetTimer);
          resetTimer = window.setTimeout(reset, 1800);
        } catch {
          status.textContent = "Copy failed";
        }
      };
      button.addEventListener("click", copyCommand);
      button.addEventListener("keydown", (event) => {
        if (event.key !== "Enter" && event.key !== " ") return;
        event.preventDefault();
        copyCommand();
      });
    })();
  </script>
</body>
</html>
`))

func RegisterPublicRoutes(mux *http.ServeMux) {
	handler := NewPublicHandler()
	mux.HandleFunc("GET /{$}", handler.page("/"))
	mux.HandleFunc("GET /pricing", handler.page("/pricing"))
	mux.HandleFunc("GET /faq", handler.page("/faq"))
	mux.HandleFunc("GET /support", handler.page("/support"))
	mux.HandleFunc("GET /privacy", handler.page("/privacy"))
	mux.HandleFunc("GET /terms", handler.page("/terms"))
}

type PublicHandler struct{}

func NewPublicHandler() PublicHandler {
	return PublicHandler{}
}

func (h PublicHandler) page(path string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		page, ok := publicPages[path]
		if !ok {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		page.Nav = primaryNav
		var body bytes.Buffer
		if err := publicTemplate.Execute(&body, page); err != nil {
			http.Error(w, "page render failed", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Cache-Control", PublicCacheControl)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(body.Bytes())
	}
}

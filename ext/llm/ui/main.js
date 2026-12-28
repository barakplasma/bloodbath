// The AI pages of PocketBase's dashboard for the llm extension (PocketOne ext/llm): Usage, and the providers $llm calls name
// as provider/model, their models with prices, and the limits every call passes first. A provider or limit is edited in a
// dialog that saves by itself. Views over llm's settings/v1 section and llm.ledger/v1.
(() => {
    // window.pocketone.llm: models and their prices for any dashboard screen (this one's model browser, an app's own
    // settings screen). Prices come in the llm contracts' units; each is shown in its kind's own unit (text per million
    // tokens, audio per minute, pictures per picture or megapixel) with where it comes from: listed by the provider,
    // measured from this app's billed calls, or unknown.
    const llm = {};
    const cache = {}; // kind → promise of its models, for this page load
    llm.KINDS = ["text", "image", "speech", "transcribe", "align", "music", "video", "embed"];
    llm.KIND_LABELS = { text: "Text", image: "Pictures", speech: "Speech", transcribe: "Transcription", align: "Word timing",
        music: "Music", video: "Video", embed: "Embeddings" };

    // list is every model of kind across the providers in AI → Providers, and failed, the providers that
    // couldn't be asked: { models, failed: [{ provider, error }] }. Cached for the page unless one failed (fresh: ask again).
    llm.list = (kind, fresh) => {
        if (fresh || !cache[kind]) {
            cache[kind] = app.pb.send(`/api/_c/llm.${kind}/v1/models`, { requestKey: null })
                .then((r) => { if (r.failed) delete cache[kind]; return { models: r.models, failed: r.failed || [] }; })
                .catch((err) => { delete cache[kind]; throw err; });
        }
        return cache[kind];
    };

    // models is list's models alone: a screen that says why some are missing uses list
    llm.models = (kind, fresh) => llm.list(kind, fresh).then((r) => r.models);

    // failures says which providers couldn't be asked, a line each
    llm.failures = (failed) => failed.map((f) => t.div(null, t.strong(null, f.provider), " didn't list its models: ", f.error));

    // forget drops the cached models: the providers changed.
    llm.forget = () => { for (const k of Object.keys(cache)) delete cache[k]; };

    // usd formats dollars with as many digits as a small price needs.
    llm.usd = (n) => {
        if (!n) return "$0";
        if (n >= 1) return "$" + n.toFixed(2);
        if (n >= 0.01) return "$" + n.toFixed(3);
        return "$" + Number(n.toPrecision(2)).toString();
    };

    const listed = (m, unit) => (m.prices || []).find((p) => p.unit === unit && p.source !== "measured");
    const measured = (m) => (m.prices || []).find((p) => p.source === "measured");
    const per = { second: [60, "min"], megapixel: [1, "megapixel"], image: [1, "picture"], "1K characters": [1, "1K characters"],
        request: [1, "call"], "1M tokens": [1, "1M tokens"], "1M input tokens": [1, "1M input tokens"],
        "1M output tokens": [1, "1M output tokens"], "1M cached input tokens": [1, "1M cached input tokens"] };
    const one = (p) => { const [k, u] = per[p.unit] || [1, p.unit]; return `${llm.usd(p.usd * k)}/${u}`; };

    // prices is a model's prices as short lines: { text, source, calls }. Text models put input and output on one line.
    llm.prices = (m) => {
        const out = [];
        const inP = listed(m, "1M input tokens"), outP = listed(m, "1M output tokens");
        if (inP || outP) {
            out.push({ source: "listed", text: [inP ? `${llm.usd(inP.usd)} in` : null, outP ? `${llm.usd(outP.usd)} out` : null]
                .filter(Boolean).join(" · ") + " per 1M tokens" });
        }
        for (const p of m.prices || []) {
            if (p.source === "measured" || ["1M input tokens", "1M output tokens", "1M cached input tokens"].includes(p.unit)) continue;
            out.push({ source: "listed", text: one(p) });
        }
        const mp = measured(m);
        if (mp) out.push({ source: "measured", calls: mp.calls, text: `${one(mp)} measured over ${mp.calls} call${mp.calls === 1 ? "" : "s"}` });
        return out;
    };

    // priceText is a model's prices on one line, or "price unknown".
    llm.priceText = (m) => llm.prices(m).map((p) => p.text).join("; ") || "price unknown";

    // rank is a number to sort a kind's models by price (cheapest first; unknown is Infinity): what its main meter costs,
    // listed if the provider lists it, else measured. Tokens are mixed three in to one out, as a typical call reads more
    // than it writes.
    llm.rank = (m) => {
        const mp = measured(m);
        const pick = (...units) => { for (const u of units) { const p = listed(m, u); if (p) return p.usd; } return null; };
        const inP = listed(m, "1M input tokens"), outP = listed(m, "1M output tokens");
        if (inP && outP) return (3 * inP.usd + outP.usd) / 4;
        let v = pick("1M output tokens", "1M input tokens", "second", "image", "megapixel", "1K characters", "request");
        if (v == null && mp) v = mp.usd;
        return v == null ? Infinity : v;
    };

    // costFor is what a model charges for a job, in dollars: job is how much of each meter the work uses, in the llm
    // contracts' price units ({ "1M input tokens": 0.006, "1M output tokens": 0.002 } is 6,000 tokens in and 2,000 out;
    // { second: 60 } is a minute of audio). Listed prices first; a model with none for the job's meters is priced at its
    // measured rate when that meter is in the job. null: the model's prices don't cover this job (or it lists none).
    llm.costFor = (m, job) => {
        if (!job) return null;
        const prices = m.prices || [];
        const pick = (source) => {
            let usd = 0, any = false;
            for (const p of prices) {
                if ((source === "measured") !== (p.source === "measured")) continue;
                const n = job[p.unit];
                if (n == null) continue;
                usd += p.usd * n;
                any = true;
            }
            return any ? usd : null;
        };
        return pick("listed") ?? pick("measured");
    };

    // partialFor is true when a model's listed prices cover only part of a text job: it lists an input price or an
    // output price but not both, so costFor leaves the other side out and the cost is at least what it says.
    llm.partialFor = (m, job) => {
        if (!job || job["1M input tokens"] == null || job["1M output tokens"] == null) return false;
        const has = (u) => (m.prices || []).some((p) => p.unit === u && p.source !== "measured");
        return has("1M input tokens") !== has("1M output tokens") && !has("1M tokens");
    };

    // label is what a model is called: its name, else its id.
    llm.label = (m) => m.name || m.id.slice(m.id.indexOf("/") + 1);

    // select is a searchable dropdown of kind's models, each with its prices and a line of its description; value() is
    // the chosen provider/model and onchange(id) gets a new one. A value no provider lists (a provider not reachable
    // now) stays as it is. job() (optional) is the work the model is picked for, as costFor takes it, and per names it
    // ("a story"): each model then also shows what that work costs on it ("≈ $0.0012 a story"), and the list is sorted
    // by that, cheapest first; a model that lists only one side of a text job's tokens shows "≥" and comes after the
    // fully priced ones, and models whose prices don't cover the job come last.
    llm.select = ({ kind, value, onchange, required = true, job = null, per = "a call" }) => {
        const state = store({ models: null, failed: [], error: "", value: value() });
        llm.list(kind).then((r) => { state.failed = r.failed; state.models = r.models.slice().sort((a, b) => llm.rank(a) - llm.rank(b) || a.id.localeCompare(b.id)); })
            .catch((err) => { state.error = err?.response?.message || err?.message || String(err); state.models = []; });
        return t.div({ className: "llm-model-select" }, () => {
            const current = state.value;
            const work = job ? job() : null;
            const cost = new Map((state.models || []).map((m) => [m.id, llm.costFor(m, work)]));
            const partial = new Map((state.models || []).map((m) => [m.id, llm.partialFor(m, work)]));
            // fully priced models first, cheapest first; then those priced on one side only; then unknown
            const key = (m) => (cost.get(m.id) == null ? 2 : partial.get(m.id) ? 1 : 0);
            const ms = work ? (state.models || []).slice().sort((a, b) => key(a) - key(b)
                || (cost.get(a.id) ?? Infinity) - (cost.get(b.id) ?? Infinity) || llm.rank(a) - llm.rank(b) || a.id.localeCompare(b.id))
                : state.models || [];
            const options = ms.map((m) => ({
                value: m.id,
                selected: m.id,
                label: () => t.div({ className: "llm-model-option" },
                    t.div(null, t.strong(null, llm.label(m)), " ", t.span({ className: "txt-hint" }, m.id)),
                    t.div({ className: "txt-sm" }, work ? t.strong(null, cost.get(m.id) == null ? `cost ${per} unknown · `
                        : `${partial.get(m.id) ? "≥" : "≈"} ${llm.usd(cost.get(m.id))} ${per} · `) : null, llm.priceText(m), m.size ? ` · ${m.size}` : ""),
                    m.description ? t.div({ className: "txt-sm txt-hint llm-model-desc" }, m.description) : null),
            }));
            if (current && !ms.some((m) => m.id === current)) options.unshift({ value: current, label: current });
            return app.components.select({
                required, searchThreshold: 0, placeholder: state.models ? "- Select a model -" : "Loading models…",
                options: () => options, value: () => state.value,
                onchange: (sel) => { if (sel?.[0] && sel[0].value !== state.value) { state.value = sel[0].value; onchange(sel[0].value); } },
            });
        }, () => (state.error ? t.div({ className: "field-help txt-danger" }, state.error)
            : state.failed.length ? t.div({ className: "field-help" }, ...llm.failures(state.failed)) : null));
    };

    const plural = (n, what) => `${n.toLocaleString("en-US")} ${what}${n === 1 ? "" : "s"}`;
    const byPrice = (a, b) => llm.rank(a) - llm.rank(b) || a.id.localeCompare(b.id);

    // about opens what there is to know about a model of a kind: the name calls use, its prices, what it can do.
    llm.about = (m, kind) => {
        const prices = llm.prices(m);
        const fact = (name, value, copy) => (value ? t.tr(null, t.th({ className: "min-width" }, name), t.td(null, value),
            t.td({ className: "col-copy" }, copy ? app.components.copyButton(copy) : null)) : null);
        const el = t.div({ className: "modal", onafterclose: (x) => x?.remove() },
            t.header({ className: "modal-header" }, t.h5({ className: "m-r-auto" }, llm.label(m))),
            t.div({ className: "modal-content" },
                m.description ? t.p({ className: "m-t-0" }, m.description) : null,
                t.table({ className: "log-view-table responsive-table" }, t.tbody(null,
                    fact("Name in calls", t.code(null, m.id), m.id),
                    fact("Kind", llm.KIND_LABELS[kind] || kind),
                    fact("Listed price", prices.filter((p) => p.source === "listed").map((p) => t.div(null, p.text))),
                    fact("Billed to this app", prices.filter((p) => p.source === "measured").map((p) => t.div(null, p.text))),
                    prices.length ? null : fact("Price", "Unknown"),
                    fact("Size", m.size),
                    fact("Context", m.contextTokens ? plural(m.contextTokens, "token") : ""),
                    fact("Can do", [m.reasoning ? "reasoning" : null, ...(m.features || [])].filter(Boolean).join(", ")),
                    fact("Languages", (m.languages || []).join(", "))))),
            t.footer({ className: "modal-footer" }, t.button({ type: "button", className: "btn transparent m-r-auto", onclick: () => app.modals.close(el) },
                t.span({ className: "txt" }, "Close"))));
        document.body.appendChild(el);
        app.modals.open(el);
    };

    // browser is every model across the providers, by kind: search, one provider's only, sort by price or name. A model
    // opens to everything known about it.
    llm.browser = ({ kinds = llm.KINDS, kind = kinds[0] } = {}) => {
        const state = store({ kind, models: null, failed: [], error: "", search: "", provider: "", sort: "price", limit: 100 });
        // load takes the kind rather than reading state.kind: a page that draws the browser in a reactive function would
        // otherwise draw it anew, back at its first kind, when another is picked
        const load = (k) => {
            Object.assign(state, { models: null, failed: [], error: "", provider: "", limit: 100 });
            llm.list(k).then((r) => { if (state.kind === k) Object.assign(state, { failed: r.failed, models: r.models }); })
                .catch((err) => { if (state.kind === k) Object.assign(state, { error: err?.response?.message || err?.message || String(err), models: [] }); });
        };
        load(kind);
        const providers = () => [...new Set((state.models || []).map((m) => m.provider))].sort();
        const rows = () => {
            const q = state.search.trim().toLowerCase();
            return state.models.filter((m) => (!state.provider || m.provider === state.provider)
                && (!q || [m.id, m.name, m.description, m.size, ...(m.features || [])].some((x) => x && String(x).toLowerCase().includes(q))))
                .sort(state.sort === "price" ? byPrice : (a, b) => llm.label(a).localeCompare(llm.label(b)));
        };
        const pick = (label, options, key, onpick) => t.div({ className: "col-md-4" }, t.div({ className: "field" }, t.label(null, label),
            app.components.select({ required: true, options, value: () => state[key],
                onchange: (sel) => { if (sel?.[0] && sel[0].value !== state[key]) { state[key] = sel[0].value; state.limit = 100; onpick?.(sel[0].value); } } })));
        const row = (m) => {
            const open = () => llm.about(m, state.kind);
            const prices = llm.prices(m);
            return t.tr({ rid: m.id, tabIndex: 0, className: "handle", onclick: open,
                onkeydown: (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); open(); } } },
                t.td({ "html-data-name": "Model" }, t.div({ className: "txt-bold" }, llm.label(m)), t.div({ className: "txt-hint txt-sm" }, m.id)),
                t.td({ "html-data-name": "Price" }, prices.length ? prices.map((p) => t.div({ className: "txt-sm" }, p.text)) : t.span({ className: "txt-hint txt-sm" }, "Unknown")),
                t.td({ "html-data-name": "Size" }, m.size || t.span({ className: "txt-hint" }, "–")),
                t.td({ className: "col-meta" }, t.i({ className: "ri-arrow-right-line", ariaHidden: true })));
        };
        return t.div({ className: "llm-model-browser" },
            t.div({ className: "grid sm m-b-sm" },
                pick("Kind", () => kinds.map((k) => ({ value: k, label: llm.KIND_LABELS[k] || k })), "kind", load),
                () => (providers().length > 1 ? pick("Provider", () => [{ value: "", label: "Every provider" }, ...providers().map((p) => ({ value: p }))], "provider") : null),
                pick("Sort", () => [{ value: "price", label: "Cheapest first" }, { value: "name", label: "By name" }], "sort"),
                t.div({ className: "col-lg-12" }, t.div({ className: "field" }, t.label(null, "Search"),
                    t.input({ type: "search", placeholder: "Name, feature, size…", value: () => state.search,
                        oninput: (e) => { state.search = e.target.value; state.limit = 100; } })))),
            () => (state.failed.length ? t.div({ className: "alert warning m-b-sm" }, t.div({ className: "content" }, ...llm.failures(state.failed))) : null),
            () => {
                if (state.error) return t.div({ className: "alert danger" }, t.div({ className: "content" }, state.error));
                if (!state.models) return t.div({ className: "block txt-center" }, t.span({ className: "loader" }));
                const ms = rows();
                if (!ms.length) return t.div({ className: "block txt-center txt-hint p-base" }, state.models.length ? "No models match." : "No models of this kind.");
                return t.div(null,
                    t.p({ className: "txt-hint txt-sm m-t-0" }, `${plural(ms.length, "model")}. `,
                        "Listed prices are the provider's own; measured ones are what this app's calls were billed. A price can vary with options (quality, size)."),
                    t.table({ className: "responsive-table" },
                        t.thead(null, t.tr(null, t.th(null, "Model"), t.th(null, "Price"), t.th(null, "Size"), t.th({ className: "col-meta" }))),
                        t.tbody(null, ...ms.slice(0, state.limit).map(row))),
                    ms.length > state.limit
                        ? t.div({ className: "txt-center m-t-sm" }, t.button({ type: "button", className: "btn sm secondary",
                            onclick: () => (state.limit += 100) }, t.span({ className: "txt" }, `Show more (${ms.length - state.limit} left)`)))
                        : null,
                );
            },
        );
    };

    window.pocketone = window.pocketone || {};
    window.pocketone.llm = llm;
})();

(() => {
    const llm = window.pocketone.llm;
    const settingsAPI = (path, body) =>
        app.pb.send("/api/_c/settings/v1" + path, body ? { method: "POST", body, requestKey: null } : { requestKey: null });
    const errText = (err) => err?.response?.message || err?.message || String(err);

    // The AI area: a header link and a sidebar with the pages of whichever AI extensions the app has. LLM's script and
    // Search's both have this block, word for word: an app may have either without the other, and they load in any order.
    const ai = ((window.pocketone ||= {}).ai ||= (() => {
        const ai = { links: [] }; // { group: "AI" | "Settings", order, href, icon, label }
        const sorted = () => ai.links.toSorted((a, b) => a.order - b.order);

        app.store.headerLinks.splice(Math.max(app.store.headerLinks.length - 1, 0), 0, { href: "#/ai", icon: "ri-sparkling-2-line", label: "AI" });
        app.routes.superuserOnly("#/ai", () => {
            window.location.replace(sorted()[0].href);
        });

        const sidebar = () => app.components.pageSidebar({ className: "ai-sidebar" }, t.nav({ className: "sidebar-content scrollable" },
            ...["AI", "Settings"].map((group) => ({ group, links: sorted().filter((l) => l.group === group) })).filter((g) => g.links.length).map((g) =>
                t.details({ className: "nav-group", open: true },
                    t.summary({ tabIndex: -1, onfocusout: () => false, onclick: () => false, onkeyup: () => false }, g.group),
                    ...g.links.map((l) => t.a({ href: l.href, className: () => `nav-item ${app.utils.isActivePath(l.href) ? "active" : ""}` },
                        t.i({ className: l.icon, ariaHidden: true }), t.span({ className: "txt" }, l.label)))))));

        // page is a page of the area. crumbs are texts, links or functions; secondary and primary are the header's buttons.
        ai.page = ({ title, crumbs = [title], secondary = [], primary = [], ...props }, ...content) => {
            app.store.title = title;
            return t.div({ className: "page page-ai", ...props }, sidebar(),
                t.div({ className: "page-content full-height" },
                    t.header({ className: "page-header flex-nowrap" },
                        t.nav({ className: "breadcrumbs" }, t.div({ className: "breadcrumb-item" }, "AI"), ...crumbs.map((c) => t.div({ className: "breadcrumb-item" }, c))),
                        t.div({ className: "page-header-secondary-btns" }, ...secondary),
                        t.div({ className: "page-header-primary-btns" }, ...primary)),
                    t.div({ className: "wrapper m-b-base" }, ...content),
                    t.footer({ className: "page-footer" }, app.components.credits())));
        };

        // modal opens a dialog, or a panel at the side (drawer), and takes it off the page once it's closed. body and
        // footer get what closes it. It stays open while busy, so what the server says is always seen.
        ai.modal = ({ title, body, footer, onsubmit, busy = () => false, drawer = false, onclose }) => {
            const id = "ai_" + app.utils.randomString();
            let el;
            const close = () => app.modals.close(el);
            el = t.div({ className: `modal ${drawer ? "" : "popup"}`, onbeforeclose: (_, forced) => forced || !busy(), onafterclose: (m) => { onclose?.(); m?.remove(); } },
                t.header({ className: "modal-header" }, t.h5({ className: "m-r-auto" }, title)),
                onsubmit ? t.form({ id, className: "modal-content", onsubmit: (e) => { e.preventDefault(); onsubmit(close); } }, body(close))
                    : t.div({ className: "modal-content" }, body(close)),
                t.footer({ className: "modal-footer" }, ...footer(close, id)));
            document.body.appendChild(el);
            app.modals.open(el);
            return close;
        };
        ai.closeButton = (close, label = "Close", busy = () => false) => t.button({ type: "button", className: "btn transparent m-r-auto", disabled: busy, onclick: close },
            t.span({ className: "txt" }, label));
        ai.submitButton = (id, label, busy = () => false) => t.button({ type: "submit", "html-form": id, className: () => `btn expanded ${busy() ? "loading" : ""}`, disabled: busy },
            t.span({ className: "txt" }, label));

        // row is a table row that opens something; links and buttons inside it keep their own clicks.
        ai.row = (open, ...cells) => t.tr({ tabIndex: 0, className: "handle",
            onclick: (e) => { if (!e.target.closest("a, button")) open(); },
            onkeydown: (e) => { if (e.target === e.currentTarget && (e.key === "Enter" || e.key === " ")) { e.preventDefault(); open(); } } },
            ...cells, t.td({ className: "col-meta" }, t.i({ className: "ri-arrow-right-line", ariaHidden: true })));

        // facts is a table of what there is to know about one thing: [name, value, text to copy]; a fact without a value is left out.
        ai.facts = (...rows) => t.table({ className: "log-view-table responsive-table" }, t.tbody(null, ...rows.filter((r) => r && r[1] != null && r[1] !== "").map(([name, value, copy]) =>
            t.tr(null, t.th({ className: "min-width" }, name), t.td(null, value), t.td({ className: "col-copy" }, copy ? app.components.copyButton(copy) : null)))));

        ai.when = (at, short = true) => app.components.formattedDate({ value: app.utils.toRFC3339Datetime(new Date(at)), short });
        ai.empty = (text, ...more) => t.div({ className: "block txt-center txt-hint p-base" }, t.p({ className: "txt-bold m-t-0" }, text), ...more);
        ai.loader = () => t.div({ className: "block txt-center p-base" }, t.span({ className: "loader lg" }));
        return ai;
    })());

    ai.links.push(
        { group: "AI", order: 1, href: "#/ai/usage", icon: "ri-bar-chart-2-line", label: "Usage" },
        { group: "Settings", order: 10, href: "#/ai/providers", icon: "ri-key-2-line", label: "Providers" },
        { group: "Settings", order: 11, href: "#/ai/models", icon: "ri-sparkling-line", label: "Models" },
        { group: "Settings", order: 12, href: "#/ai/limits", icon: "ri-speed-up-line", label: "Limits" },
    );
    // the section llm has in settings/v1 is edited here, so Settings → Extensions links to it
    (window.pocketone.settingsPages ||= {}).llm = { title: "LLM", href: "#/ai/providers" };

    // ---- What the pages share

    // field is a stock form field: the box (label and input), with its help text under it. input is a text input, or a pick.
    function field(label, input, hint) {
        const id = "llm_" + app.utils.randomString();
        if (typeof input === "function") input = input(id);
        else input.id = id;
        return t.div(null, t.div({ className: "field" }, t.label({ htmlFor: id }, label), input), hint ? t.div({ className: "field-help" }, hint) : null);
    }

    // pick is a field's dropdown of { value, label } options, with one always chosen.
    const pick = (options, value, onpick) => (id) => app.components.select({
        id, required: true, options, value, onchange: (sel) => sel?.[0] && sel[0].value !== value() && onpick(sel[0].value),
    });
    const alertBox = (message) => t.div({ className: `alert ${message.kind}` }, t.div({ className: "content" }, message.text));
    const addButton = (label, onclick) => t.button({ type: "button", className: "btn", onclick }, t.i({ className: "ri-add-line", ariaHidden: true }), t.span({ className: "txt" }, label));
    const right = (props) => ({ ...props, style: "text-align:right;white-space:nowrap" });

    const number = (n) => n.toLocaleString("en-US");
    const count = (n, what) => `${number(n)} ${what}${n === 1 ? "" : "s"}`;
    const money = (usd) => "$" + usd.toFixed(usd && usd < 0.01 ? 4 : 2);
    // exact is a limit's own amount, with every digit it has: $0.015, not $0.02.
    const exact = (usd) => "$" + usd.toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 20 });
    const kindLabel = (k) => llm.KIND_LABELS[k] || k;

    // The settings: llm's section in settings/v1, { providers, limits, types, kinds }. Each page reads it when it opens.
    const settings = store({ view: null, error: "" });
    async function loadSettings() {
        try {
            settings.view = (await settingsAPI("/get?extension=llm")).values;
            settings.error = "";
        } catch (err) {
            settings.error = errText(err);
        }
    }
    const withSettings = (draw) => () => (settings.error ? alertBox({ kind: "danger", text: settings.error }) : settings.view ? draw(settings.view) : ai.loader());
    const typeOf = (type) => settings.view.types.find((x) => x.type === type) || { type, title: type };

    // sent is a provider or limit as /save takes it, without what only the page shows. A provider sent without a key
    // keeps its saved one.
    const sentProvider = (p) => ({ name: p.name.trim(), type: p.type, endpoint: (p.endpoint || "").trim(), account: (p.account || "").trim(), key: p.key || "" });
    const sentLimit = (l) => ({ scope: l.scope, window: l.window, metric: l.metric, amount: Number(l.amount) || 0, kind: l.kind || "", model: (l.model || "").trim() });

    // save makes one change to the settings as they are now, not as they were when the page loaded, so what another tab
    // or admin saved meanwhile stays. list is "providers" or "limits"; old is the entry to change (null adds next), and
    // next what replaces it (null removes it). It throws what the server refuses.
    async function save(list, old, next) {
        const now = (await settingsAPI("/get?extension=llm")).values;
        const sent = list === "providers" ? sentProvider : sentLimit;
        const i = old ? now[list].findIndex((x) => JSON.stringify(sent(x)) === JSON.stringify(sent(old))) : now[list].length;
        if (i < 0) {
            settings.view = now;
            throw new Error("This was changed or removed somewhere else since the page loaded. Close this and look at it again.");
        }
        now[list].splice(i, 1, ...(next ? [next] : []));
        const { providers, limits } = now;
        settings.view = (await settingsAPI("/save", { extension: "llm",
            values: { providers: providers.map(sentProvider), limits: limits.map(sentLimit) } })).values;
        llm.forget();
    }

    // run saves from a dialog: it closes on success, and shows what was refused otherwise.
    async function run(state, close, list, old, next) {
        Object.assign(state, { saving: true, message: null });
        try {
            await save(list, old, next);
            state.saving = false;
            close();
            const saved = list === "providers" && old?.keySet && settings.view.providers.find((p) => p.name === next.name.trim());
            app.toasts.success(saved && !saved.keySet ? `Saved. ${saved.name} has no key now: the old one was only for where it was before.` : "Saved.",
                saved && !saved.keySet ? { duration: 8000 } : {});
        } catch (err) {
            state.saving = false;
            // the server says which limit it means by number, and a dialog has only the one
            state.message = { kind: "danger", text: errText(err).replace(/^(.*: )?limit \d+: /, "") };
        }
    }

    // removeButton asks, then takes an entry out and closes its dialog.
    const removeButton = (state, close, question, list, old) => t.button({ type: "button", className: "btn transparent danger", disabled: () => state.saving,
        onclick: () => app.modals.confirm(question, async () => {
            try {
                await save(list, old, null);
                close();
                app.toasts.success("Removed.");
            } catch (err) {
                app.checkApiError(err);
            }
        }) }, t.span({ className: "txt" }, "Remove"));

    // ---- Providers

    const icons = { vultr: "ri-server-line", cloudflare: "ri-cloud-line", openrouter: "ri-route-line", openai: "ri-plug-line" };

    // check asks a provider whether its key works: the saved one, or what a dialog has typed.
    async function check(p) {
        try {
            const r = await settingsAPI("/test", { extension: "llm", values: { providers: [sentProvider(p)] } });
            return r.ok ? { kind: "success", text: p.key || p.keySet ? "The provider answered with this key." : "The provider answered." } : { kind: "danger", text: r.message };
        } catch (err) {
            return { kind: "danger", text: errText(err) };
        }
    }

    // providerDialog edits a provider, or adds one (no old).
    function providerDialog(old) {
        // freeName is the type's suggested name, numbered when another provider has it.
        const freeName = (type) => {
            const base = typeOf(type).name || type;
            let name = base;
            for (let n = 2; settings.view.providers.some((p) => p.name === name && p.name !== old?.name); n++) name = base + n;
            return name;
        };
        const first = settings.view.types[0].type;
        const state = store({
            type: old?.type || first, name: old?.name || freeName(first), endpoint: old?.endpoint || "", account: old?.account || "", key: "",
            saving: false, testing: false, message: null,
        });
        // the server keeps a saved key only while the provider is the same one at the same place
        const keepsKey = () => !!old?.keySet && ["name", "type", "endpoint", "account"].every((k) => state[k].trim() === (old[k] || ""));
        const edit = (key) => (e) => { state[key] = e.target.value; state.message = null; };
        const typed = () => ({ name: state.name, type: state.type, endpoint: state.endpoint, account: state.account, key: state.key, keySet: keepsKey() });

        // setType switches the type: its endpoint and account go, and a name still at the old type's suggestion follows.
        function setType(type) {
            const base = typeOf(state.type).name || state.type;
            if (!state.name || state.name === base || (state.name.startsWith(base) && /^\d+$/.test(state.name.slice(base.length)))) state.name = freeName(type);
            Object.assign(state, { type, endpoint: "", account: "", key: "", message: null });
        }

        const endpoint = (type) => field("Endpoint",
            t.input({ type: "url", required: !typeOf(type).endpoint, value: () => state.endpoint, placeholder: typeOf(type).endpoint || "https://…/v1", oninput: edit("endpoint") }),
            typeOf(type).endpoint ? `Leave empty for ${typeOf(type).endpoint}` : "Include the version path, like /v1.");

        ai.modal({
            title: old ? `Edit ${old.name}` : "Add provider",
            busy: () => state.saving,
            onsubmit: (close) => run(state, close, "providers", old, typed()),
            body: () => t.div({ className: "grid" },
                t.div({ className: "col-lg-12" }, field("Provider",
                    pick(() => settings.view.types.map((x) => ({ value: x.type, label: x.title })), () => state.type, setType), () => typeOf(state.type).about || "")),
                t.div({ className: "col-lg-12" }, field("Name",
                    t.input({ type: "text", required: true, autocomplete: "off", value: () => state.name, oninput: edit("name") }),
                    t.span(null, "Models are named ", t.code(null, () => `${state.name || "name"}/…`)))),
                () => (typeOf(state.type).account ? t.div({ className: "col-lg-12" }, field("Account ID",
                    t.input({ type: "text", required: true, value: () => state.account, autocomplete: "off", oninput: edit("account") }),
                    "In your Cloudflare dashboard's URL, or under Account home.")) : null),
                () => (state.type === "openai" ? t.div({ className: "col-lg-12" }, endpoint(state.type)) : null),
                t.div({ className: "col-lg-12" }, field(() => (typeOf(state.type).account ? "API token" : "API key"),
                    t.input({ type: "password", autocomplete: "new-password", value: () => state.key,
                        placeholder: () => (keepsKey() ? `${old.keyHint || "Saved"} (leave empty to keep it)` : ""), oninput: edit("key") }),
                    () => (old?.keySet && !keepsKey() ? "Enter the key again: it's kept only for the same name, type, endpoint and account."
                        : typeOf(state.type).account ? "A token with Workers AI permission." : ""))),
                () => (state.type === "openai" || typeOf(state.type).account ? null : t.div({ className: "col-lg-12" }, t.details({ className: "accordion", open: !!old?.endpoint },
                    t.summary(null, t.span({ className: "txt" }, "More options")), endpoint(state.type)))),
                () => (state.message ? t.div({ className: "col-lg-12" }, alertBox(state.message)) : null)),
            footer: (close, id) => [
                ai.closeButton(close, "Cancel", () => state.saving),
                old ? removeButton(state, close, `Remove "${old.name}"? Calls to ${old.name}/… models stop working, and its key is deleted.`, "providers", old) : null,
                t.button({ type: "button", className: () => `btn secondary ${state.testing ? "loading" : ""}`, disabled: () => state.testing || state.saving,
                    onclick: async () => {
                        Object.assign(state, { testing: true, message: null });
                        state.message = await check(typed());
                        state.testing = false;
                    } }, t.span({ className: "txt" }, "Test")),
                ai.submitButton(id, "Save", () => state.saving)],
        });
    }

    app.routes.superuserOnly("#/ai/providers", (route) => {
        const tests = store({ by: {} }); // provider name → { testing } or { kind, text }, for this visit
        const add = () => providerDialog(null);

        async function test(p) {
            const id = app.utils.randomString();
            tests.by = { ...tests.by, [p.name]: { testing: true, id } };
            const result = await check(p);
            if (tests.by[p.name]?.id === id) tests.by = { ...tests.by, [p.name]: result };
        }

        // a saved provider's test no longer says anything about it
        const load = () => { tests.by = {}; return loadSettings(); };
        load().then(() => { if (route.query.new && settings.view) { app.utils.replaceHashQueryParams({ new: "" }); add(); } });
        const watcher = watch(() => settings.view, () => (tests.by = {}));

        const row = (p) => ai.row(() => providerDialog(p),
            t.td({ "html-data-name": "Provider" }, t.div({ className: "flex gap-10" }, t.i({ className: `${icons[p.type] || "ri-plug-line"} txt-hint`, ariaHidden: true }),
                t.div(null, t.div({ className: "txt-bold" }, p.name), t.div({ className: "txt-hint txt-sm" }, typeOf(p.type).title)))),
            t.td({ "html-data-name": "Key" }, p.keySet ? t.span({ className: "txt-hint" }, p.keyHint || "Saved") : t.span({ className: "label" }, "No key"),
                () => (tests.by[p.name]?.text ? t.div({ className: `txt-sm m-t-5 ${tests.by[p.name].kind === "danger" ? "txt-danger" : "txt-success"}` }, tests.by[p.name].text) : null)),
            t.td({ className: "min-width" }, t.button({ type: "button", ariaLabel: `Test ${p.name}`, className: () => `btn sm secondary ${tests.by[p.name]?.testing ? "loading" : ""}`,
                disabled: () => !!tests.by[p.name]?.testing, onclick: () => test(p) }, t.span({ className: "txt" }, "Test"))));

        return ai.page({ title: "Providers", onunmount: () => watcher.unwatch(), secondary: [app.components.refreshButton({ onclick: load })], primary: [addButton("Add provider", add)] },
            t.p({ className: "m-t-0 txt-hint" }, "The companies whose AI models your app can call with ", t.code(null, "$llm"), ", on your own keys."),
            withSettings((view) => (view.providers.length
                ? t.table({ className: "responsive-table" },
                    t.thead(null, t.tr(null, t.th(null, "Provider"), t.th(null, "Key"), t.th(null), t.th({ className: "col-meta" }))),
                    t.tbody(null, ...view.providers.map(row)))
                : ai.empty("No AI provider yet.", t.p(null, "Add one to call its models.")))));
    });

    // ---- Models

    app.routes.superuserOnly("#/ai/models", () => {
        loadSettings();
        const data = store({ fresh: 0 });
        return ai.page({ title: "Models", secondary: [app.components.refreshButton({ onclick: () => { llm.forget(); data.fresh++; } })] },
            t.p({ className: "m-t-0 txt-hint" }, "Every model your providers offer, named as calls name it. ",
                "Prices are in each kind's own unit: text per million tokens, audio per minute, pictures per picture or megapixel."),
            withSettings((view) => {
                data.fresh; // Refresh draws the list anew
                return view.providers.length ? llm.browser() : noProvider("Add one to see its models.");
            }));
    });

    const noProvider = (text) => ai.empty("No AI provider yet.", t.p(null, text), t.a({ className: "btn sm", href: "#/ai/providers?new=1" }, t.span({ className: "txt" }, "Add provider")));

    // ---- Limits: scope × window × metric ≤ amount, optionally one kind or one model

    const METRICS = [
        { value: "cost", label: "US dollars" },
        { value: "output", label: "Output tokens" },
        { value: "input", label: "Input tokens" },
        { value: "calls", label: "Calls" },
    ];
    const WINDOWS = [{ value: "day", label: "a day (UTC)" }, { value: "month", label: "a month (UTC)" }];

    // amountText writes n in a limit's metric: "$0.10", "200,000 output tokens", "1 call".
    const amountText = (l, n) => (l.metric === "cost" ? money(n) : count(n, { output: "output token", input: "input token", calls: "call" }[l.metric]));

    // limitText is a limit as a sentence: "$0.10 a day", "20 calls a month, only Video".
    const limitText = (l) => `${l.metric === "cost" ? exact(l.amount) : amountText(l, l.amount)} ${l.window === "day" ? "a day" : "a month"}`
        + (l.model ? `, only ${l.model}` : "") + (l.kind ? `, only ${kindLabel(l.kind)}` : "");

    // GROUPS are who a limit can be for, as the page lists them; scopes are the limits each group holds, with how the
    // page and the dialog name them.
    const GROUPS = [
        { title: "The whole app", none: "No limit: the app can spend any amount.",
            scopes: [{ value: "app", label: "The whole app", prefix: "" }] },
        { title: "Signed-in users", none: "No limit of their own. Only the whole app's limits count their calls.",
            scopes: [{ value: "user", label: "Each signed-in user", prefix: "Each user: " }] },
        { title: "Guests", none: "",
            scopes: [{ value: "guests", label: "All guests together", prefix: "All guests together: " },
                { value: "guest", label: "Each guest", prefix: "Each guest: " }] },
    ];

    // limitDialog edits a limit, or adds one (no old) for a group's scope.
    function limitDialog(group, old, scope = group.scopes[0].value) {
        const start = old || { scope, window: "day", metric: "cost", amount: 1 };
        const state = store({ scope: start.scope, window: start.window, metric: start.metric, amount: String(start.amount), kind: start.kind || "", model: start.model || "",
            saving: false, message: null });
        const edit = (key) => (v) => { state[key] = v; state.message = null; };
        ai.modal({
            title: `${old ? "Edit limit" : "Add limit"}: ${group.title}`,
            busy: () => state.saving,
            onsubmit: (close) => run(state, close, "limits", old, sentLimit(state)),
            body: () => t.div({ className: "grid" },
                group.scopes.length > 1
                    ? t.div({ className: "col-lg-12" }, field("Who", pick(() => group.scopes, () => state.scope, edit("scope")),
                        "Guests can start over by clearing their cookies, so only a limit for all of them together caps what they spend."))
                    : null,
                t.div({ className: "col-md-4" }, field(() => (state.metric === "cost" ? "At most ($)" : "At most"),
                    t.input({ type: "number", min: 0, step: () => (state.metric === "cost" ? "any" : "1"), required: true, value: () => state.amount,
                        oninput: (e) => edit("amount")(e.target.value) }))),
                t.div({ className: "col-md-4" }, field("Of", pick(() => METRICS, () => state.metric, edit("metric")))),
                t.div({ className: "col-md-4" }, field("Per", pick(() => WINDOWS, () => state.window, edit("window")))),
                t.div({ className: "col-lg-12 field-help m-t-0" }, "Tokens and calls are whole numbers. 0 refuses every call the limit counts."),
                t.div({ className: "col-lg-12" }, t.details({ className: "accordion", open: !!(start.kind || start.model) },
                    t.summary(null, t.span({ className: "txt" }, "More options")),
                    t.div({ className: "grid" },
                        t.div({ className: "col-md-6" }, field("Count only this kind",
                            pick(() => [{ value: "", label: "Every kind" }, ...settings.view.kinds.map((k) => ({ value: k, label: kindLabel(k) }))], () => state.kind, edit("kind")))),
                        t.div({ className: "col-md-6" }, field("Count only this model",
                            t.input({ type: "text", placeholder: "Every model", value: () => state.model, oninput: (e) => edit("model")(e.target.value) }),
                            t.span(null, "As ", t.code(null, "provider/model"))))))),
                () => (state.message ? t.div({ className: "col-lg-12" }, alertBox(state.message)) : null)),
            footer: (close, id) => [
                ai.closeButton(close, "Cancel", () => state.saving),
                old ? removeButton(state, close, `Remove the limit "${limitText(old)}"?`, "limits", old) : null,
                ai.submitButton(id, "Save", () => state.saving)],
        });
    }

    function limitRow(group, l) {
        // used: only limits many callers share have one number to show
        const full = l.used != null && l.used >= l.amount;
        const share = l.used == null || !l.amount ? 0 : Math.min(l.used / l.amount, 1);
        return ai.row(() => limitDialog(group, l),
            t.td({ "html-data-name": "Limit" }, group.scopes.find((s) => s.value === l.scope).prefix + limitText(l)),
            t.td({ "html-data-name": "Used", style: "width:45%" },
                l.amount === 0 ? [t.span({ className: "label danger" }, "Off"), t.span({ className: "txt-sm txt-hint m-l-5" }, "Refuses every call it counts.")]
                    : l.used == null ? t.span({ className: "txt-hint txt-sm" }, "Counted for each one apart")
                        : [
                            t.div({ className: "txt-sm" }, full ? t.span({ className: "label danger m-r-5" }, "Used up") : null,
                                `${amountText(l, l.used)} used ${l.window === "day" ? "today" : "this month"}`
                                + (full ? `. Calls are refused until ${l.window === "day" ? "00:00 UTC" : "the 1st (UTC)"}.` : `, ${amountText(l, l.amount - l.used)} left.`)),
                            t.div({ ariaHidden: true, style: "height:4px;border-radius:2px;margin-top:5px;overflow:hidden;background:var(--surfaceAlt3Color)" },
                                t.div({ style: `height:100%;width:${share * 100}%;background:var(${full ? "--dangerColor" : "--infoColor"})` }))]));
    }

    function limitGroup(view, group) {
        const limits = view.limits.filter((l) => group.scopes.some((s) => s.value === l.scope));
        // guest calls are refused unless a limit for all guests together counts them
        const guests = group.scopes.some((s) => s.value === "guests");
        const caps = limits.filter((l) => l.scope === "guests");
        const off = guests && !caps.length;
        const some = guests && !off && !caps.some((l) => !l.kind && !l.model);
        return t.section({ className: "m-b-base", ariaLabel: group.title },
            t.div({ className: "flex gap-10 m-b-sm" },
                t.h6({ className: "m-0" }, group.title), off ? t.span({ className: "label warning" }, "Off") : null,
                t.button({ type: "button", className: "btn sm secondary m-l-auto", ariaLabel: off ? null : `Add limit: ${group.title}`,
                    onclick: () => limitDialog(group, null, guests && !off ? "guest" : undefined) },
                    t.i({ className: "ri-add-line", ariaHidden: true }), t.span({ className: "txt" }, off ? "Allow guests" : "Add limit"))),
            off ? t.p({ className: "txt-hint" }, "Guest calls are refused until you set a limit for all guests together, unless the app's own code caps them.") : null,
            some ? t.p({ className: "txt-hint" }, "The limits for all guests together count only some kinds or models. Other guest calls are refused, unless the app's own code caps them.") : null,
            limits.length ? t.table({ className: "responsive-table" }, t.thead(null, t.tr(null, t.th(null, "Limit"), t.th(null, "Used"), t.th({ className: "col-meta" }))),
                t.tbody(null, ...limits.map((l) => limitRow(group, l)))) : group.none ? t.p({ className: "txt-hint" }, group.none) : null);
    }

    app.routes.superuserOnly("#/ai/limits", () => {
        loadSettings();
        return ai.page({ title: "Limits", secondary: [app.components.refreshButton({ onclick: loadSettings })] },
            t.p({ className: "m-t-0 m-b-base txt-hint" }, "Who can use the models, and how much."),
            withSettings((view) => GROUPS.map((group) => limitGroup(view, group))),
            t.details({ className: "accordion" }, t.summary(null, t.span({ className: "txt" }, "How calls are counted")),
                t.div({ className: "content" }, "The app's code says whom a call is for with ", t.code(null, "$llm.for(e)"), "; plain ", t.code(null, "$llm"),
                    " counts only toward the whole app. Limits are checked before a call and counted after it, so the last one can go over by its own cost.")));
    });

    // ---- Usage: what the calls in the ledger used, from llm.ledger/v1

    // PERIODS are the ranges to report on; since gives a range's first UTC day. Months make a year readable.
    const utcDay = (y, m, d) => new Date(Date.UTC(y, m, d));
    const dayKey = (d) => d.toISOString().slice(0, 10);
    const PERIODS = [
        { value: "today", label: "Today", since: (y, m, d) => utcDay(y, m, d) },
        { value: "7d", label: "Last 7 days", since: (y, m, d) => utcDay(y, m, d - 6) },
        { value: "30d", label: "Last 30 days", since: (y, m, d) => utcDay(y, m, d - 29) },
        { value: "month", label: "This month", since: (y, m) => utcDay(y, m, 1) },
        { value: "12m", label: "Last 12 months", since: (y, m) => utcDay(y, m - 11, 1), months: true },
    ];
    const BY = [{ value: "model", label: "Model" }, { value: "kind", label: "Kind" }, { value: "subject", label: "Person" }, { value: "day", label: "Day" }];
    const VIA = { go: "The app's own code", http: "The HTTP API", mcp: "MCP", internal: "An extension in the app" };
    const TOP = 100, FIRST = 8, PAGE = 20;

    const dollars = (row) => row.costMicroUSD / 1e6;
    const amountOf = (row, shown) => (shown === "cost" ? dollars(row) : shown === "calls" ? row.calls : row.input + row.output);
    const ledger = (op, query) => app.pb.send(`/api/_c/llm.ledger/v1/${op}`, { query, requestKey: null });
    const compact = (n) => n.toLocaleString("en-US", { notation: n >= 10000 ? "compact" : "standard", maximumFractionDigits: 1 });
    const tokens = (row) => (row.input || row.output ? `${number(row.input)} in, ${number(row.output)} out` : row.seconds ? count(Math.round(row.seconds), "second") : "–");
    const dateText = (key, months) => new Date(`${key}${months ? "-01" : ""}T00:00:00Z`)
        .toLocaleDateString("en-US", { timeZone: "UTC", month: "short", ...(months ? { year: "numeric" } : { day: "numeric" }) });
    const cost = (c) => `${c.estimated ? "≈ " : ""}${money(dollars(c))}`;

    // A subject is whom a call was for: "user:users/abc" is a record, "guest:…" a visitor, "" nobody in particular.
    const userOf = (subject) => { const m = /^user:([^/]+)\/(.+)$/.exec(subject); return m && { collection: m[1], id: m[2] }; };
    const people = store({ names: {} });

    // loadNames finds what to call the users in subjects: their email or name. One who's gone keeps their id.
    async function loadNames(subjects) {
        const wanted = {};
        for (const s of new Set(subjects)) {
            const u = userOf(s);
            if (u && !people.names[s]) (wanted[u.collection] ||= []).push(u.id);
        }
        for (const [collection, ids] of Object.entries(wanted)) {
            if (!app.store.collections.some((c) => c.name === collection)) continue; // a deleted collection
            const found = await app.pb.collection(collection).getFullList({ requestKey: null,
                filter: ids.map((id) => app.pb.filter("id = {:id}", { id })).join(" || ") });
            people.names = { ...people.names, ...Object.fromEntries(found.map((r) => [`user:${collection}/${r.id}`, r.email || r.name || r.id])) };
        }
    }

    function person(subject) {
        const u = userOf(subject);
        if (u) {
            return t.a({ href: `#/collections?collection=${encodeURIComponent(u.collection)}&record=${encodeURIComponent(u.id)}`, title: subject },
                () => people.names[subject] || u.id);
        }
        if (!subject) return t.span({ className: "txt-hint", title: "Calls made with plain $llm" }, "The app itself");
        if (subject.startsWith("guest:ip:")) return t.span(null, `Guest at ${subject.slice(9)}`);
        if (subject.startsWith("guest:")) return t.span({ title: subject }, `Guest ${subject.slice(6, 14)}`);
        return t.span(null, subject); // a name an onCall handler gave it
    }

    function callPanel(c) {
        ai.modal({
            title: "Call", drawer: true,
            body: () => ai.facts(
                ["Refused", c.refused ? t.span({ className: "txt-danger" }, c.refused) : ""],
                ["Cost", c.refused ? "" : money(dollars(c)) + (c.estimated ? ", worked out from the model's listed price" : "")],
                ["Input tokens", c.input ? number(c.input) + (c.cached ? `, ${number(c.cached)} of them cached` : "") : ""],
                ["Output tokens", c.output ? number(c.output) : ""],
                ["Audio or video", c.seconds ? count(Math.round(c.seconds * 10) / 10, "second") : ""],
                ["Kind", kindLabel(c.kind)],
                ["Model", t.code(null, c.model), c.model],
                ["Person", person(c.subject)],
                ["When", ai.when(c.created, false)],
                ["Made through", VIA[c.via] || c.via],
                ["Job", c.job ? t.code(null, c.job) : "", c.job],
                ["ID", t.code(null, c.id), c.id]),
            footer: (close) => [ai.closeButton(close)],
        });
    }

    app.routes.superuserOnly("#/ai/usage", (route) => {
        const asked = route.query.period?.[0];
        const usage = store({ period: PERIODS.some((p) => p.value === asked) ? asked : "30d", shown: "cost", by: "model", status: "",
            totals: null, days: [], rows: [], all: false, calls: [], more: false, ever: true, loading: false, error: "" });
        const periodOf = () => PERIODS.find((p) => p.value === usage.period);
        const sinceDate = () => { const n = new Date(); return periodOf().since(n.getUTCFullYear(), n.getUTCMonth(), n.getUTCDate()); };
        const callsQuery = (offset) => ({ since: dayKey(sinceDate()), status: usage.status, limit: PAGE, offset });

        // load asks for the chosen period. A choice made while an older one is still on its way wins.
        let asking = 0;
        async function load() {
            const id = ++asking;
            usage.loading = true;
            usage.error = "";
            try {
                const since = dayKey(sinceDate());
                const [totals, days, rows, list] = await Promise.all([ledger("spent", { since }), ledger("summary", { since, by: "day", limit: 1000 }),
                    ledger("summary", { since, by: usage.by, limit: TOP }), ledger("calls", callsQuery(0))]);
                const ever = totals.calls + totals.refused > 0 || (await ledger("calls", { limit: 1 })).calls.length > 0;
                if (id !== asking) return;
                Object.assign(usage, { totals, days: days.rows, rows: rows.rows, calls: list.calls, more: list.more, ever });
                await loadNames([...(usage.by === "subject" ? rows.rows.map((r) => r.key) : []), ...list.calls.map((c) => c.subject)]);
            } catch (err) {
                if (id === asking) usage.error = errText(err);
            }
            if (id === asking) usage.loading = false;
        }

        async function moreCalls() {
            const id = asking;
            try {
                const list = await ledger("calls", callsQuery(usage.calls.length));
                if (id !== asking) return;
                // a call made meanwhile moves the pages along by one
                const have = new Set(usage.calls.map((c) => c.id));
                usage.calls = [...usage.calls, ...list.calls.filter((c) => !have.has(c.id))];
                usage.more = list.more;
                await loadNames(list.calls.map((c) => c.subject));
            } catch (err) {
                app.checkApiError(err);
            }
        }

        const choose = (key) => (v) => { usage[key] = v; usage.all = false; load(); };
        const setPeriod = (v) => { usage.status = ""; app.utils.replaceHashQueryParams({ period: v }); choose("period")(v); };

        // bars is the period's days (or months), those without calls included, oldest first.
        function bars() {
            const { months } = periodOf();
            const width = months ? 7 : 10;
            const sums = {};
            for (const row of usage.days) sums[row.key.slice(0, width)] = (sums[row.key.slice(0, width)] || 0) + amountOf(row, usage.shown);
            const out = [];
            for (const d = sinceDate(); d <= new Date(); months ? d.setUTCMonth(d.getUTCMonth() + 1) : d.setUTCDate(d.getUTCDate() + 1)) {
                const key = dayKey(d).slice(0, width);
                out.push({ label: dateText(key, months), n: sums[key] || 0 });
            }
            return out;
        }

        function chart() {
            const list = bars();
            const most = Math.max(...list.map((b) => b.n));
            const text = (n) => (usage.shown === "cost" ? money(n) : count(n, usage.shown === "calls" ? "call" : "token"));
            if (!most) return t.p({ className: "txt-hint" }, usage.shown === "cost" ? "Nothing spent in this period." : "Nothing in this period.");
            // the axis ends at a round number: 1, 2 or 5 times a power of ten
            const unit = 10 ** Math.floor(Math.log10(most));
            const top = [1, 2, 5, 10].map((k) => k * unit).find((n) => n >= most * 0.9999);
            const short = (n) => (usage.shown === "cost" ? "$" + Number(n.toPrecision(3)) : compact(n));
            const line = (at, n) => t.div({ ariaHidden: true, style: `position:absolute;left:0;right:0;bottom:${at}%;border-top:1px solid var(--surfaceAlt3Color)` },
                t.span({ className: "txt-hint txt-sm", style: "position:absolute;right:100%;margin-right:8px;transform:translateY(-50%);white-space:nowrap" }, short(n)));
            const marks = [...new Set([0, Math.floor((list.length - 1) / 2), list.length - 1])];
            return t.div({ style: "padding:10px 0 0 60px" },
                t.div({ style: "position:relative;height:160px;display:flex;gap:2px" }, line(0, 0), line(50, top / 2), line(100, top),
                    ...list.map((b) => t.div({ tabIndex: 0, role: "img", className: "llm-usage-bar", ariaLabel: app.attrs.tooltip(`${b.label}: ${text(b.n)}`),
                        style: "position:relative;flex:1;min-width:0;height:100%;display:flex;align-items:flex-end;justify-content:center" },
                        b.n ? t.div({ style: `width:100%;max-width:24px;height:${(b.n / top) * 100}%;min-height:2px;border-radius:4px 4px 0 0;background:var(--infoColor)` }) : null))),
                t.div({ ariaHidden: true, className: "txt-hint txt-sm", style: "display:flex;justify-content:space-between;margin-top:5px" },
                    ...marks.map((i) => t.span(null, list[i].label))));
        }

        // stat is one of the period's numbers; pressing it draws that number in the chart.
        const stat = (shown, label, value, note) => t.div({ className: "col-md-4" },
            t.button({ type: "button", ariaPressed: () => String(usage.shown === shown), onclick: () => (usage.shown = shown),
                style: () => "display:block;width:100%;height:100%;text-align:left;cursor:pointer;color:inherit;font:inherit;padding:12px 15px;border-radius:var(--borderRadius);background:var(--surfaceAlt1Color);"
                    + `border:1px solid var(${usage.shown === shown ? "--infoColor" : "--surfaceAlt3Color"})` },
                t.div({ className: "txt-hint txt-sm" }, label), t.div({ style: "font-size:1.5em;line-height:1.5" }, value),
                note ? t.div({ className: "txt-hint txt-sm" }, note) : null));

        const nameOf = (key) => ({ model: () => t.code(null, key), kind: () => kindLabel(key), subject: () => person(key), day: () => dateText(key) }[usage.by]());
        const cell = (name, ...content) => t.td(right({ "html-data-name": name }), ...content);

        const breakdown = () => {
            const rows = usage.all ? usage.rows : usage.rows.slice(0, FIRST);
            return t.div(null, t.table({ className: "responsive-table" },
                t.thead(null, t.tr(null, t.th(null, BY.find((b) => b.value === usage.by).label), t.th(right(), "Spent"), t.th(right(), "Calls"), t.th(right(), "Used"))),
                t.tbody(null, ...rows.map((row) => t.tr(null, t.td({ "html-data-name": BY.find((b) => b.value === usage.by).label }, nameOf(row.key)), cell("Spent", money(dollars(row))),
                    cell("Calls", number(row.calls), row.refused ? t.div({ className: "txt-hint txt-sm" }, `${number(row.refused)} refused`) : null), cell("Used", tokens(row)))))),
                usage.rows.length > rows.length ? t.div({ className: "txt-center m-t-sm" }, t.button({ type: "button", className: "btn sm secondary", onclick: () => (usage.all = true) },
                    t.span({ className: "txt" }, `${usage.rows.length - rows.length} more`))) : null,
                usage.all && usage.rows.length === TOP ? t.p({ className: "txt-hint txt-sm" }, `Only the first ${TOP} are listed.`) : null);
        };

        const callTable = () => t.table({ className: "responsive-table" },
            t.thead(null, t.tr(null, t.th(null, "When"), t.th(null, "Model"), t.th(null, "Person"), t.th(right(), "Cost"), t.th({ className: "col-meta" }))),
            t.tbody(null, ...usage.calls.map((c) => ai.row(() => callPanel(c),
                t.td({ "html-data-name": "When", className: "min-width" }, ai.when(c.created)),
                t.td({ "html-data-name": "Model" }, t.code(null, c.model), t.div({ className: "txt-hint txt-sm" }, kindLabel(c.kind))),
                t.td({ "html-data-name": "Person" }, person(c.subject)),
                cell("Cost", c.refused ? t.span({ className: "label danger" }, "Refused") : cost(c), c.refused ? null : t.div({ className: "txt-hint txt-sm" }, tokens(c)))))));

        const section = (title, ...controls) => t.div({ className: "flex gap-10 m-b-sm m-t-base" }, t.h6({ className: "m-0 m-r-auto" }, title), ...controls);
        const small = (label, options, key, onpick) => t.div({ style: "width:170px" }, field(label, pick(() => options, () => usage[key], onpick)));

        loadSettings();
        load();

        return ai.page({ title: "Usage", secondary: [app.components.refreshButton({ onclick: load })] },
            t.div({ className: "flex gap-10 m-b-base" },
                t.p({ className: "m-0 m-r-auto txt-hint" }, "What your app's calls used and cost. Days and months are in UTC."),
                () => (usage.loading ? t.span({ className: "loader sm" }) : null),
                () => (usage.ever ? small("Period", PERIODS, "period", setPeriod) : null)),
            () => {
                if (usage.error) return alertBox({ kind: "danger", text: usage.error });
                const s = usage.totals;
                if (!s) return ai.loader();
                if (!usage.ever) {
                    return settings.view && !settings.view.providers.length ? noProvider("Add one, and what its models cost shows here.")
                        : ai.empty("No calls yet.", t.p(null, t.a({ href: "#/ai/models" }, "See the models"), " your app can call."));
                }
                if (!s.calls && !s.refused) return ai.empty("No calls in this period.");
                return t.div(null,
                    t.div({ className: "grid sm" }, stat("cost", "Spent", money(dollars(s))),
                        stat("calls", "Calls", number(s.calls), s.refused ? `${number(s.refused)} refused` : null),
                        stat("tokens", "Tokens", compact(s.input + s.output))),
                    () => (usage.period === "today" ? null : t.div(null, section(periodOf().months ? "By month" : "By day"), chart)),
                    section("Where it goes", small("Group by", BY, "by", choose("by"))),
                    breakdown,
                    section("Latest calls", s.refused ? small("Show", [{ value: "", label: "All calls" }, { value: "ok", label: "Answered" }, { value: "refused", label: "Refused" }], "status", choose("status")) : null),
                    () => (usage.calls.length ? callTable() : t.p({ className: "txt-hint" }, "None in this period.")),
                    () => (usage.more ? t.div({ className: "txt-center m-t-sm" }, t.button({ type: "button", className: "btn sm secondary", onclick: moreCalls },
                        t.span({ className: "txt" }, "Show more"))) : null));
            });
    });
})();

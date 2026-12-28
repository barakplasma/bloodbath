// Search's pages in PocketBase's dashboard, in its AI area (PocketOne ext/llm-search). Search lists the buckets and the app's
// one embedding model; a bucket has its sources (files, folders, zips, text, web pages, Git repositories, collections) and
// the documents they became. Try it searches buckets, or chats with a model that answers from them. They call
// llm.search/v1, and llm.text/v1 and llm.embed/v1 for the chat and the choice of models. The same screens in Superdash are in
// ../superdash. Served at /_/extensions/llm-search/main.js.
(() => {
    const api = "/api/_c/llm.search/v1";
    const send = (path, body) =>
        app.pb.send(api + path, body !== undefined ? { method: "POST", body, requestKey: null } : { requestKey: null });
    const query = (path, params) => send(path + "?" + new URLSearchParams(params));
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
        { group: "AI", order: 2, href: "#/ai/search", icon: "ri-search-2-line", label: "Search" },
        { group: "AI", order: 3, href: "#/ai/try", icon: "ri-flask-line", label: "Try it" },
    );

    const bucketHref = (name) => "#/ai/search/" + encodeURIComponent(name);
    const tryHref = (tab, buckets) => "#/ai/try?" + new URLSearchParams({ tab, buckets: buckets.join(",") });
    const recordHref = (r) => `#/collections?collection=${encodeURIComponent(r.collection)}&record=${encodeURIComponent(r.id)}`;

    const style = document.createElement("style");
    style.textContent = `
        .search-dropzone { border: 2px dashed var(--surfaceAlt3Color); border-radius: var(--borderRadius); padding: var(--spacing);
            text-align: center; color: var(--surfaceTxtHintColor); }
        .search-dropzone.over { border-color: var(--infoColor); background: var(--surfaceAlt1Color); }
        .search-num { text-align: right !important; font-variant-numeric: tabular-nums; white-space: nowrap; }
        .search-name { word-break: break-word; }
        .search-passage { border: 1px solid var(--surfaceAlt3Color); border-radius: var(--borderRadius); padding: 10px 12px; margin-bottom: 10px; }
        .search-passage pre, .search-text { white-space: pre-wrap; word-break: break-word; margin: 8px 0 0; max-height: 240px; overflow: auto; font-size: var(--smFontSize); }
        .search-text { max-height: none; }
        .search-turn { margin-bottom: var(--spacing); }
        .search-turn summary { cursor: pointer; color: var(--surfaceTxtHintColor); font-size: var(--smFontSize); margin: 8px 0; }
        .search-answer { line-height: 1.55; } .search-answer pre { white-space: pre-wrap; }`;
    document.head.append(style);

    const count = (n, what) => `${n.toLocaleString("en-US")} ${what}${n === 1 ? "" : "s"}`;
    const fmtBytes = (n) => (n >= 1 << 20 ? (n / (1 << 20)).toFixed(1) + " MB" : n >= 1024 ? Math.round(n / 1024) + " KB" : n + " B");
    const fmtCost = (micro) => (!micro ? "" : micro < 100 ? "less than $0.0001" : "$" + (micro / 1e6).toFixed(micro < 10000 ? 4 : 2));
    // put replaces what a page shows only when it's different: the page isn't drawn again for nothing while it follows along
    const put = (data, changes) => { for (const [k, v] of Object.entries(changes)) if (JSON.stringify(data[k]) !== JSON.stringify(v)) data[k] = v; };
    // ask is a yes or no question. It answers once its dialog is out of the way, so another can follow.
    const ask = (question, yesButton) => new Promise((answer) => {
        const later = (yes) => () => { setTimeout(() => answer(yes), 50); };
        app.modals.confirm(question, later(true), later(false), { yesButton, noButton: "Skip it" });
    });

    // field is a stock form field, with its help text under it.
    function field(label, input, hint) {
        const id = "search_" + app.utils.randomString();
        if (typeof input === "function") input = input(id);
        else input.id = id;
        return t.div(null, t.div({ className: "field" }, t.label({ htmlFor: id }, label), input), hint ? t.div({ className: "field-help" }, hint) : null);
    }
    const bound = (obj, key, props = {}) => t.input({ type: "text", ...props, value: () => obj[key], oninput: (e) => (obj[key] = e.target.value) });
    const pick = (options, value, onpick, props = {}) => (id) => app.components.select({
        id, required: true, options, value, onchange: (sel) => sel?.[0] && sel[0].value !== value() && onpick(sel[0].value), ...props,
    });
    const alertBox = (kind, ...content) => t.div({ className: `alert ${kind} m-b-base` }, t.div({ className: "content" }, ...content));
    const button = (icon, label, onclick, cls = "") => t.button({ type: "button", className: `btn ${cls}`, onclick },
        icon ? t.i({ className: icon, ariaHidden: true }) : null, t.span({ className: "txt" }, label));
    const tabs = (all, current, onpick) => t.nav({ className: "tabs-header m-b-base" }, ...all.map(([key, label]) =>
        t.button({ type: "button", className: () => `tab-item ${current() === key ? "active" : ""}`, onclick: () => onpick(key) }, t.span({ className: "txt" }, label))));

    // embed and text are what llm.embed/v1 and llm.text/v1 list: the models ({ id: "provider/model", name, prices }), and
    // setupUrl, the page where providers are added, and failed, the providers that couldn't be asked ({ provider, error })
    const embed = store({ loaded: false, models: [], failed: [], setupUrl: "", error: "" });
    const text = store({ loaded: false, models: [], failed: [], setupUrl: "", error: "" });
    async function loadModels(list, contract) {
        try {
            const r = await app.pb.send(`/api/_c/${contract}/models`, { requestKey: null });
            Object.assign(list, { models: r.models, failed: r.failed || [], setupUrl: r.setupUrl || "", error: "" });
        } catch (err) {
            Object.assign(list, { models: [], failed: [], setupUrl: "",
                error: err?.status === 404 ? `no extension in this app provides ${contract}` : errText(err) });
        }
        list.loaded = true;
    }
    const modelLabel = (m) => {
        const p = (m.prices || []).find((x) => /token/i.test(x.unit));
        return (m.name || m.id) + (p ? ` ($${p.usd} per ${p.unit})` : "");
    };
    const failures = (list) => list.failed.map((f) => t.div(null, t.strong(null, f.provider), " didn't list its models: ", f.error));
    const setupLink = (list, label) => (list.setupUrl
        ? t.div({ className: "m-t-sm" }, t.a({ className: "btn sm", href: list.setupUrl }, t.span({ className: "txt" }, label))) : null);
    // noModels is the notice shown while there's no model to choose: what's missing, and a link to where it's added
    function noModels(list, what, then) {
        if (!list.loaded || list.models.length) return null;
        return alertBox("warning", ...(list.error ? [`The ${what} models couldn't be listed: ${list.error}`]
            : list.failed.length ? [`There are no ${what} models to choose from now. ${then}`, ...failures(list), setupLink(list, "Check your providers")]
                : [`There are no ${what} models to choose from yet. Add an AI provider that has them. ${then}`, setupLink(list, "Add a provider")]));
    }
    const noEmbedModels = () => noModels(embed, "embedding", "Anything not embedded yet waits until there is one.");

    // ---- How things are doing, in words: { text, tone, busy, error }

    const stateLabel = (s) => [
        t.span({ className: `label ${s.tone || ""}` }, s.busy ? t.span({ className: "loader sm" }) : null, s.text),
        s.error ? t.div({ className: "txt-sm txt-danger m-t-5 search-name" }, s.error) : null];
    function bucketState(b) {
        if (b.errors) return { text: `${b.errors} failed`, tone: "danger" };
        if (!b.documents) return { text: "Empty" };
        return b.pending ? { text: `${count(b.pending, "document")} waiting to be embedded`, tone: "info" } : { text: "Ready to search", tone: "success" };
    }
    // model is the app's embedding model, "" for none
    function sourceState(s, model) {
        if (s.status === "error") return { text: "Couldn't read it", error: s.error, tone: "danger" };
        if (s.status === "reading") return { text: "Reading…", busy: true, tone: "info" };
        if (s.pending && !model) return { text: "Waiting for an embedding model", error: s.error, tone: "warning" };
        if (s.pending) return { text: `Embedding: ${s.embedded} of ${count(s.chunks, "chunk")}`, busy: true, error: s.error, tone: "info" };
        if (s.embedded < s.chunks) return { text: `${count(s.chunks - s.embedded, "chunk")} failed`, error: s.error, tone: "danger" }; // its documents say why
        return { text: "Ready to search", error: s.error, tone: "success" };
    }
    function documentState(d, model) {
        if (d.status === "ready") return { text: "Ready", tone: "success" };
        if (d.status === "error") return { text: "Failed", error: d.error, tone: "danger" };
        if (!model) return { text: "Waiting for an embedding model", tone: "warning" };
        if (d.status === "embedding" || d.embedded > 0) return { text: `Embedding: ${d.embedded} of ${count(d.chunks, "chunk")}`, busy: true, tone: "info" };
        return { text: "In line" };
    }

    // follow runs load now and then again while it answers true (something is being read or embedded), until stop
    function follow(load) {
        let timer = null, gone = false;
        const run = async () => {
            clearTimeout(timer);
            const busy = await load();
            clearTimeout(timer);
            if (busy && !gone) timer = setTimeout(run, 2000);
        };
        run();
        return { again: run, stop: () => { gone = true; clearTimeout(timer); } };
    }

    // ---- Search: the buckets, and the embedding model

    app.routes.superuserOnly("#/ai/search", () => {
        const data = store({ buckets: null, status: null, error: "" });
        const live = follow(async () => {
            try {
                const [l, status] = await Promise.all([send("/buckets"), send("/status")]);
                put(data, { buckets: l.buckets, status, error: "" });
                return !!status.model && status.embedded < status.chunks;
            } catch (err) {
                data.error = errText(err);
            }
        });
        loadModels(embed, "llm.embed/v1");

        const row = (b) => ai.row(() => (window.location.hash = bucketHref(b.name)),
            t.td({ "html-data-name": "Bucket" }, t.a({ className: "txt-bold", href: bucketHref(b.name) }, b.title || b.name),
                b.title && b.title !== b.name ? t.span({ className: "txt-hint txt-sm m-l-5" }, b.name) : null,
                b.description ? t.div({ className: "txt-hint txt-sm" }, b.description) : null,
                b.owner ? t.div({ className: "txt-hint txt-sm" }, `Made by ${b.owner}`) : null),
            t.td({ "html-data-name": "Documents", className: "search-num" }, b.documents.toLocaleString("en-US")),
            t.td({ "html-data-name": "Size", className: "search-num" }, fmtBytes(b.bytes)),
            t.td({ "html-data-name": "Status" }, stateLabel(bucketState(b))));

        return ai.page({ title: "Search", onunmount: live.stop, secondary: [app.components.refreshButton({ onclick: live.again })],
            primary: [button("ri-add-line", "New bucket", newBucket)] },
            t.p({ className: "m-t-0 txt-hint" }, "The content your app searches and grounds its AI answers in, in buckets. Your app can make the ones it needs."),
            noEmbedModels,
            () => {
                if (data.error) return alertBox("danger", data.error);
                if (!data.buckets) return ai.loader();
                if (!data.buckets.length) return ai.empty("No buckets yet.", button("ri-add-line", "New bucket", newBucket, "sm"));
                return t.table({ className: "responsive-table" },
                    t.thead(null, t.tr(null, t.th(null, "Bucket"), t.th({ className: "search-num" }, "Documents"), t.th({ className: "search-num" }, "Size"), t.th(null, "Status"), t.th({ className: "col-meta" }))),
                    t.tbody(null, ...data.buckets.map(row)));
            },
            () => {
                const st = data.status;
                if (!st?.model) return null;
                const listed = embed.models.some((m) => m.id === st.model);
                const pct = st.chunks ? Math.floor((100 * st.embedded) / st.chunks) : 100;
                return t.div({ className: "m-t-base" },
                    t.p({ className: "txt-hint" }, "Every bucket is embedded with ", t.code(null, st.model), ". ",
                        embed.models.some((m) => m.id !== st.model) ? t.button({ type: "button", className: "link-primary", onclick: () => changeModel(st, live.again) }, "Change the model") : null),
                    embed.models.length && !listed ? alertBox("warning", "None of your providers lists this model now. Bring its provider back, or change to another model.", ...failures(embed), setupLink(embed, "Check your providers")) : null,
                    st.embedded < st.chunks ? t.div(null,
                        t.p({ className: "txt-hint txt-sm" }, `Embedded: ${st.embedded.toLocaleString("en-US")} of ${count(st.chunks, "chunk")} (${pct}%). Chunks not done yet are found by keywords.`),
                        t.div({ ariaHidden: true, style: "height:6px;border-radius:3px;background:var(--surfaceAlt3Color);overflow:hidden" },
                            t.div({ style: `height:100%;width:${pct}%;background:var(--infoColor)` }))) : null);
            });
    });

    function newBucket() {
        const state = store({ name: "", title: "", description: "", saving: false, error: "" });
        ai.modal({
            title: "New bucket", busy: () => state.saving,
            onsubmit: async (close) => {
                Object.assign(state, { saving: true, error: "" });
                try {
                    const name = state.name.trim();
                    // ensure answers with a bucket that's already there, and leaves it as it is
                    if ((await send("/buckets")).buckets.some((b) => b.name === name)) throw new Error("There's already a bucket with this name.");
                    await send("/ensure", { name, title: state.title.trim(), description: state.description.trim() });
                    state.saving = false;
                    close();
                    window.location.hash = bucketHref(name);
                } catch (err) {
                    Object.assign(state, { saving: false, error: errText(err) });
                }
            },
            body: () => t.div({ className: "grid" },
                t.div({ className: "col-lg-12" }, field("Name", bound(state, "name", { required: true, autofocus: true, autocomplete: "off", maxLength: 64, pattern: "[A-Za-z0-9][A-Za-z0-9_\\-]*", placeholder: "docs" }),
                    "What your app's code calls it: letters, digits, - and _. It can't be changed later.")),
                t.div({ className: "col-lg-12" }, field("Title", bound(state, "title"))),
                t.div({ className: "col-lg-12" }, field("What belongs in it", bound(state, "description"))),
                () => (state.error ? t.div({ className: "col-lg-12 txt-danger" }, state.error) : null)),
            footer: (close, id) => [ai.closeButton(close, "Cancel", () => state.saving), ai.submitButton(id, "Create", () => state.saving)],
        });
    }

    function changeModel(st, done) {
        const state = store({ model: "", saving: false, error: "" });
        ai.modal({
            title: "Change the embedding model", busy: () => state.saving,
            onsubmit: async (close) => {
                if (!state.model) return;
                Object.assign(state, { saving: true, error: "" });
                try {
                    await send("/set-model", { model: state.model });
                    state.saving = false;
                    close();
                    done();
                } catch (err) {
                    Object.assign(state, { saving: false, error: errText(err) });
                }
            },
            body: () => [
                t.p({ className: "m-t-0" }, "One model embeds every bucket, so any of them can be searched together. It's ", t.code(null, st.model), " now."),
                field("Change to", pick(() => embed.models.filter((m) => m.id !== st.model).map((m) => ({ value: m.id, label: modelLabel(m) })), () => state.model, (v) => (state.model = v),
                    { placeholder: "- Select a model -" })),
                st.chunks ? t.div({ className: "alert warning m-t-base" }, t.div({ className: "content" },
                    `This embeds ${count(st.chunks, "chunk")} again. Your AI provider may charge for it. Search keeps working by keywords meanwhile.`)) : null,
                () => (state.error ? t.p({ className: "txt-danger" }, state.error) : null)],
            footer: (close, id) => [ai.closeButton(close, "Cancel", () => state.saving), ai.submitButton(id, "Change the model", () => state.saving)],
        });
    }

    // ---- A document

    // documentText is a document's text, from this extension's own /api/_ext/llm-search/document
    function documentText({ bucket, source, name }) {
        const data = store({ shown: null, error: "" });
        app.pb.send("/api/_ext/llm-search/document", { query: { bucket, source, name }, requestKey: null })
            .then((shown) => (data.shown = shown))
            .catch((err) => (data.error = err?.response?.message || err?.message || String(err)));

        // the whole of it is a protected file, which a link opens with a short-lived token
        async function openFile() {
            const tab = window.open("", "_blank"); // now: a browser blocks one that's opened after waiting
            try {
                tab.location = app.pb.buildURL(data.shown.file) + "?token=" + encodeURIComponent(await app.pb.files.getToken({ requestKey: null }));
            } catch (err) {
                tab?.close();
                app.checkApiError(err);
            }
        }

        return t.div(null, () => {
            if (data.error) return t.p({ className: "txt-danger" }, data.error);
            const shown = data.shown;
            if (!shown) return t.span({ className: "loader" });
            if (shown.problem) return t.p({ className: "txt-danger" }, `The text can't be shown: ${shown.problem}`);
            return [
                shown.whole ? null : t.p({ className: "txt-hint" }, "This is the start of it. ",
                    t.button({ type: "button", className: "link-primary", onclick: openFile }, "Open all of it")),
                t.pre({ className: "search-text" }, shown.text)];
        });
    }

    // openDocument shows one of a bucket's documents: what's known about it, and its text
    function openDocument({ bucket, source, name }) {
        const data = store({ d: null, model: "", error: "" });
        Promise.all([query("/documents", { bucket, source, prefix: name }), send("/status")])
            .then(([l, st]) => {
                data.model = st.model;
                data.d = l.documents.find((d) => d.name === name);
                if (!data.d) data.error = "It isn't in the bucket any more.";
            })
            .catch((err) => (data.error = errText(err)));
        ai.modal({
            title: name, drawer: true,
            body: () => [
                () => {
                    if (data.error) return alertBox("danger", data.error);
                    const d = data.d;
                    if (!d) return ai.loader();
                    return ai.facts(
                        ["Status", stateLabel(documentState(d, data.model))],
                        ["Source", source === name ? "" : source],
                        ["Record", d.record ? t.a({ href: recordHref(d.record) }, "Open the record it was made from") : ""],
                        ["Size", fmtBytes(d.size)],
                        ["Chunks", d.chunks.toLocaleString("en-US")],
                        ["Split as", d.kind],
                        ["Tokens", `about ${d.tokens.toLocaleString("en-US")}`],
                        ["Cost to embed", fmtCost(d.costMicroUSD)],
                        ["Changed", ai.when(d.updated, false)]);
                },
                t.div({ className: "m-t-base" }, documentText({ bucket, source, name }))],
            footer: (close) => [ai.closeButton(close)],
        });
    }

    // ---- Adding files: each file or zip is a source, a folder is one too, sent file by file

    const MAX_FILE = 10 << 20, MAX_ZIP = 100 << 20, MAX_IN_FOLDER = 1 << 20;
    const isZip = (name) => /\.zip$/i.test(name);

    // skipped is what the server leaves out of zips and repositories too
    const skipDirs = new Set(["node_modules", "vendor", "__pycache__"]);
    const lockfiles = new Set(["package-lock.json", "yarn.lock", "pnpm-lock.yaml", "bun.lockb", "go.sum", "Cargo.lock", "composer.lock", "Gemfile.lock", "poetry.lock", "uv.lock"]);
    const skipped = (path) => {
        const parts = path.split("/"), name = parts.pop();
        return name.startsWith(".") || lockfiles.has(name) || parts.some((p) => p.startsWith(".") || skipDirs.has(p));
    };

    // filesIn is a dropped folder's files, { path, file }, by their path in it
    async function filesIn(dir, prefix = "") {
        const reader = dir.createReader(), out = [];
        for (;;) {
            const some = await new Promise((yes, no) => reader.readEntries(yes, no)); // up to 100 at a time
            if (!some.length) return out;
            for (const e of some) {
                if (skipped(prefix + e.name + (e.isDirectory ? "/x" : ""))) continue;
                if (e.isDirectory) out.push(...await filesIn(e, prefix + e.name + "/"));
                else out.push({ path: prefix + e.name, file: await new Promise((yes, no) => e.file(yes, no)) });
            }
        }
    }

    async function sha256(blob) {
        const buf = await crypto.subtle.digest("SHA-256", await blob.arrayBuffer());
        return [...new Uint8Array(buf)].map((b) => b.toString(16).padStart(2, "0")).join("");
    }

    // upload sends a file as the request body
    async function upload(bucket, file, replace) {
        const q = new URLSearchParams({ bucket, name: file.name, ...(replace ? { replace } : {}) });
        const res = await fetch(app.pb.buildURL(api + "/upload?" + q), {
            method: "POST", body: file, headers: { Authorization: app.pb.authStore.token, "Content-Type": "application/octet-stream" },
        });
        if (!res.ok) throw new Error((await res.json().catch(() => ({}))).message || res.statusText);
    }

    // mayReplace asks before a source takes the place of one with the same name
    async function mayReplace(sources, name) {
        const same = sources.find((s) => s.name === name);
        return !same || ask(`Replace ${name} (${count(same.documents, "document")})? Unchanged files cost nothing; files it no longer has are removed.`, "Replace");
    }

    // addFile adds a file or zip, in place of the source named replace when given
    async function addFile(bucket, sources, file, replace) {
        if (file.size > (isZip(file.name) ? MAX_ZIP : MAX_FILE)) throw new Error(`it's over ${isZip(file.name) ? 100 : 10} MB`);
        if (!replace) {
            if (!(await mayReplace(sources, file.name))) return;
            // browsers hash only on https and localhost: elsewhere a duplicate goes in without the question
            const hash = crypto.subtle ? await sha256(file) : null;
            const twin = hash && !sources.some((s) => s.name === file.name) && sources.find((s) => s.hash === hash);
            if (twin && !(await ask(`${file.name} is the same as ${twin.name}, already in this bucket. Add it again anyway?`, "Add it"))) return;
        }
        await upload(bucket, file, replace);
    }

    // addFolder sends a folder's text files, then has the server drop the ones it no longer has
    async function addFolder(bucket, sources, source, files, say) {
        if (!(await mayReplace(sources, source))) return;
        const keep = [], failed = [];
        const wanted = files.filter((f) => !skipped(f.path) && f.file.size <= MAX_IN_FOLDER);
        for (const [i, { path, file }] of wanted.entries()) {
            say(`${source}: ${i + 1} of ${wanted.length}, ${path}`);
            try {
                const content = await file.text();
                if (content.includes("\0")) continue; // binary
                await send("/put", { bucket, source, path, text: content });
                keep.push(path);
            } catch (err) {
                failed.push({ path, why: errText(err) });
            }
        }
        if (!keep.length) throw new Error(failed[0]?.why ?? "there are no text files in it");
        // one that failed keeps the version that's there
        await send("/prune", { bucket, source, keep: [...keep, ...failed.map((f) => f.path)] });
        if (failed.length) throw new Error(`${failed.length} not added. ${failed[0].path}: ${failed[0].why}`);
    }

    // ---- Add source

    // field types whose text a collection source can search
    const searchable = new Set(["text", "editor", "email", "url", "select", "json"]);

    // addSource opens the dialog, with a tab for each kind of source. sources() are the bucket's now; done reads them again.
    function addSource(bucket, title, sources, done) {
        const state = store({ tab: "files", over: false, busy: false, progress: "", problems: [], error: "",
            url: "", kind: "", every: "day", detected: "", name: "", text: "", collection: "", fields: [], filter: "" });
        let close = null, detecting = null;

        // run does each job in turn, then closes the dialog, or stays to say what failed
        async function run(jobs) {
            if (state.busy || !jobs.length) return;
            Object.assign(state, { busy: true, problems: [] });
            const problems = [];
            for (const { name, go } of jobs) {
                state.progress = `Adding ${name}`;
                try {
                    await go();
                } catch (err) {
                    problems.push(`${name}: ${errText(err)}`);
                }
            }
            Object.assign(state, { busy: false, progress: "", problems });
            done();
            if (!problems.length) close();
        }
        const fileJobs = (files) => files.map((f) => ({ name: f.name, go: () => addFile(bucket, sources(), f) }));
        const folderJob = (name, files) => ({ name, go: async () => addFolder(bucket, sources(), name, await files(), (s) => (state.progress = s)) });

        function drop(e) {
            e.preventDefault();
            state.over = false;
            // both are gone once this returns
            const entries = [...e.dataTransfer.items].map((i) => i.webkitGetAsEntry?.()).filter(Boolean);
            const files = [...e.dataTransfer.files];
            run(entries.length
                ? entries.map((en) => (en.isDirectory ? folderJob(en.name, () => filesIn(en))
                    : { name: en.name, go: async () => addFile(bucket, sources(), await new Promise((yes, no) => en.file(yes, no))) }))
                : fileJobs(files));
        }
        function choose(folder) {
            const input = t.input({ type: "file", multiple: true });
            input.webkitdirectory = folder;
            input.onchange = () => {
                const files = [...input.files];
                if (!folder) return run(fileJobs(files));
                if (!files.length) return;
                const name = files[0].webkitRelativePath.split("/")[0];
                run([folderJob(name, () => files.map((file) => ({ file, path: file.webkitRelativePath.slice(name.length + 1) })))]);
            };
            input.click();
        }

        // detect asks the server how a URL would be read, once typing pauses
        function detect() {
            clearTimeout(detecting);
            state.detected = "";
            const url = state.url.trim();
            if (!/^https?:\/\/[^/]+\.[^/]+/.test(url)) return;
            detecting = setTimeout(async () => {
                state.detected = "Asking the server whether it's a Git repository…";
                const kind = await send("/detect-url", { url }).then((r) => r.kind, () => "");
                if (state.url.trim() !== url) return;
                state.detected = kind === "git" ? "It's a Git repository." : kind === "page" ? "It isn't a Git repository, so it's read as a web page." : "";
            }, 600);
        }

        const collection = () => app.store.collections.find((c) => c.name === state.collection);
        function pickCollection(name) {
            state.collection = name;
            state.fields = collection().fields.filter((f) => !f.hidden && !f.system && (f.type === "text" || f.type === "editor")).map((f) => f.name);
        }

        async function submit(name, path, body) {
            Object.assign(state, { busy: true, error: "" });
            try {
                if (await mayReplace(sources(), name)) {
                    await send(path, body);
                    state.busy = false;
                    done();
                    close();
                }
            } catch (err) {
                state.error = errText(err);
            }
            state.busy = false;
        }
        function onsubmit() {
            if (state.tab === "url") return submit(state.url.trim(), "/add-url", { bucket, url: state.url.trim(), every: state.every, kind: state.kind || undefined });
            if (state.tab === "text") return submit(state.name.trim(), "/add", { bucket, name: state.name.trim(), text: state.text, kind: "text" });
            if (state.tab !== "collection") return;
            if (!state.collection) return (state.error = "Choose a collection.");
            if (!state.fields.length) return (state.error = "Check at least one field to search.");
            submit(state.collection, "/follow", { bucket, collection: state.collection, fields: [...state.fields], filter: state.filter.trim() });
        }

        const TABS = {
            files: () => t.div({
                className: () => `search-dropzone ${state.over ? "over" : ""}`,
                ondragover: (e) => { e.preventDefault(); state.over = true; }, ondragleave: () => (state.over = false), ondrop: drop,
            },
                t.p({ className: "m-t-0" }, "Drop files, folders or zips here"),
                t.div({ className: "flex gap-10", style: "justify-content:center" },
                    ...[["Choose files", false], ["Choose a folder", true]].map(([label, folder]) =>
                        t.button({ type: "button", className: "btn sm secondary", disabled: () => state.busy, onclick: () => choose(folder) }, t.span({ className: "txt" }, label)))),
                t.p({ className: "txt-sm m-b-0" }, "Text files: Markdown, text or code, up to 10 MB each, or a zip of them up to 100 MB. A folder's files are each up to 1 MB.")),
            url: () => t.div({ className: "grid" },
                t.div({ className: "col-lg-12" }, field("Address", t.input({ type: "url", required: true, placeholder: "https://example.com/docs or https://github.com/owner/repo",
                    value: () => state.url, oninput: (e) => { state.url = e.target.value; detect(); } }), () => state.detected)),
                t.div({ className: "col-md-6" }, field("Read it as", pick(() => [{ value: "", label: "Whichever it is" }, { value: "git", label: "A Git repository" }, { value: "page", label: "A web page" }],
                    () => state.kind, (v) => (state.kind = v)))),
                t.div({ className: "col-md-6" }, field("Read it again", pick(() => [{ value: "", label: "Only when I refresh it" }, { value: "hour", label: "Every hour" }, { value: "day", label: "Every day" }, { value: "week", label: "Every week" }],
                    () => state.every, (v) => (state.every = v)))),
                t.div({ className: "col-lg-12 field-help m-t-0" }, "A web page is one document. A repository is its default branch's text files and recent commits, without binaries, lockfiles, node_modules or vendor.")),
            text: () => t.div({ className: "grid" },
                t.div({ className: "col-lg-12" }, field("Name", bound(state, "name", { required: true, placeholder: "characters.md" }), "Text named .md is split at its headings.")),
                t.div({ className: "col-lg-12" }, field("Text", t.textarea({ rows: 10, required: true, value: () => state.text, oninput: (e) => (state.text = e.target.value) })))),
            collection: () => t.div({ className: "grid" },
                t.div({ className: "col-lg-12" }, field("Collection", pick(() => app.store.collections.filter((c) => !c.system && !c.name.startsWith("_")).map((c) => ({ value: c.name })),
                    () => state.collection, pickCollection), () => (sources().some((s) => s.kind === "collection" && s.name === state.collection)
                    ? "This bucket already follows it: adding it again replaces its fields and filter." : "Each record is a document, kept in sync as records are saved and deleted."))),
                () => {
                    const col = collection();
                    if (!col) return null;
                    const fields = col.fields.filter((f) => !f.hidden && !f.primaryKey && searchable.has(f.type)).map((f) => f.name);
                    const flip = (name) => (state.fields = fields.filter((f) => (f === name) !== state.fields.includes(f))); // in the collection's order
                    return t.fieldset({ className: "col-lg-12", style: "border:0;margin:0;padding:0" },
                        t.legend({ className: "m-b-5" }, "Fields to search ", t.span({ className: "txt-hint txt-sm" }, () => (state.fields.length ? `(${state.fields[0]} is each record's title)` : ""))),
                        fields.length ? t.div({ className: "flex flex-wrap gap-15" }, ...fields.map((f) => {
                            const id = "search_" + app.utils.randomString();
                            return t.div({ className: "field", style: "width:auto" }, t.input({ id, type: "checkbox", checked: () => state.fields.includes(f), onchange: () => flip(f) }), t.label({ htmlFor: id }, f));
                        })) : t.span({ className: "txt-hint" }, "This collection has no text fields to search."));
                },
                t.div({ className: "col-lg-12" }, field("Only records matching", bound(state, "filter", { placeholder: "published = true" }), "A filter, as in the API. Leave empty for every record."))),
        };

        ai.modal({
            title: `Add to ${title}`, busy: () => state.busy, onsubmit, onclose: () => clearTimeout(detecting),
            body: (shut) => {
                close = shut;
                return [
                    tabs([["files", "Files"], ["url", "Web page or Git"], ["text", "Text"], ["collection", "Collection"]], () => state.tab,
                        (tab) => { if (!state.busy) Object.assign(state, { tab, error: "", problems: [] }); }),
                    () => TABS[state.tab](),
                    () => (state.progress ? t.p({ className: "txt-hint", ariaLive: "polite" }, t.span({ className: "loader sm m-r-5" }), state.progress) : null),
                    () => (state.problems.length ? t.div({ className: "alert danger m-t-base" }, t.div({ className: "content" }, ...state.problems.map((p) => t.div(null, p)))) : null),
                    () => (state.error ? t.p({ className: "txt-danger" }, state.error) : null)];
            },
            footer: (shut, id) => [ai.closeButton(shut, "Close", () => state.busy),
                () => (state.tab === "files" ? null : ai.submitButton(id, "Add source", () => state.busy))],
        });
    }

    // ---- A bucket: its sources and documents

    const kindIcon = { file: "ri-file-text-line", text: "ri-text", folder: "ri-folder-line", dir: "ri-hard-drive-2-line", zip: "ri-file-zip-line", page: "ri-global-line", git: "ri-git-branch-line", collection: "ri-database-2-line" };
    const kindName = { file: "File", text: "Pasted text", folder: "Dropped folder", dir: "Folder on the server", zip: "Zip",
        page: "Web page", git: "Git repository", collection: "Collection" };
    const everyName = { hour: "Every hour", day: "Every day", week: "Every week" };
    const refreshes = {
        page: "Fetch the page again now", git: "Read the repository again now", collection: "Read every record again now",
        zip: "Split the zip again now", dir: "Read the folder again now: changed files are embedded again, removed ones leave",
    };

    app.routes.superuserOnly("#/ai/search/{bucket}", (route) => {
        const name = route.params.bucket;
        const data = store({ loaded: false, bucket: null, sources: [], model: "", error: "", replacing: "",
            tab: route.query.tab?.[0] === "documents" ? "documents" : "sources",
            documents: null, source: route.query.source?.[0] || "", find: "", page: 0 });
        const title = () => data.bucket?.title || name;

        const live = follow(async () => {
            try {
                const [bucket, l, st] = await Promise.all([query("/bucket", { name }), query("/sources", { bucket: name }), send("/status")]);
                put(data, { bucket, sources: l.sources, model: st.model, error: "", loaded: true });
                app.store.title = title();
                if (data.tab === "documents") await loadDocuments();
                // follow embedding while it runs, not while it waits for a model: nothing would change
                return (bucket.pending > 0 && !!st.model) || l.sources.some((s) => s.status === "reading");
            } catch (err) {
                data.error = err?.status === 404 ? `There's no bucket named ${name}.` : errText(err);
            }
        });
        loadModels(embed, "llm.embed/v1");

        async function loadDocuments() {
            const source = data.source;
            // a source that's gone lists none
            const l = await query("/documents", { bucket: name, ...(source ? { source } : {}) }).catch((err) => { if (err?.status === 404) return { documents: [] }; throw err; });
            if (source === data.source) put(data, { documents: l.documents });
        }
        // show opens a tab, and for Documents one source's or all; the address follows
        function show(tab, source = "") {
            Object.assign(data, { tab, source, documents: null, find: "", page: 0 });
            app.utils.replaceHashQueryParams({ tab: tab === "documents" ? tab : "", source });
            if (tab === "documents") loadDocuments().catch((err) => app.checkApiError(err));
        }

        // newVersion picks a file or zip that takes a source's place, whatever it's called now
        function newVersion(src) {
            const input = t.input({ type: "file" });
            input.onchange = async () => {
                const file = input.files[0];
                if (!file) return;
                data.replacing = `Replacing ${src.name} with ${file.name}`;
                try {
                    await addFile(name, data.sources, file, src.name);
                } catch (err) {
                    app.toasts.error(errText(err));
                }
                data.replacing = "";
                live.again();
            };
            input.click();
        }

        // ---- A source's panel

        const sourceNamed = (n) => data.sources.find((s) => s.name === n);
        // oneDocument: a file, text or page is a source with a document of the same name
        const oneDocument = (s) => ["file", "text", "page"].includes(s.kind) && s.documents === 1;

        function sourcePanel(sourceName) {
            const act = async (fn) => {
                try {
                    await fn();
                    live.again();
                } catch (err) {
                    app.toasts.error(errText(err));
                }
            };
            ai.modal({
                title: sourceName, drawer: true,
                body: (close) => () => {
                    const s = sourceNamed(sourceName);
                    if (!s) return t.p({ className: "txt-hint" }, "It isn't in this bucket any more.");
                    return ai.facts(
                        ["Status", stateLabel(sourceState(s, data.model))],
                        ["Kind", kindName[s.kind] || s.kind],
                        ["Address", s.url ? t.a({ href: s.url, target: "_blank", rel: "noopener noreferrer" }, s.url) : "", s.url],
                        ["Folder", s.path],
                        ["Only", s.include?.join(", ")],
                        ["Without", s.exclude?.join(", ")],
                        ["Links to", s.pageURL],
                        ["Fields", s.fields?.join(", ")],
                        ["Records", s.kind === "collection" ? s.filter ? t.code(null, s.filter) : "All of them" : ""],
                        ["Documents", t.button({ type: "button", className: "link-primary", onclick: () => {
                            close();
                            if (oneDocument(s)) openDocument({ bucket: name, source: s.name, name: s.name });
                            else show("documents", s.name);
                        } }, oneDocument(s) ? "Open its document" : count(s.documents, "document"))],
                        ["Chunks", s.chunks.toLocaleString("en-US")],
                        ["Size", fmtBytes(s.bytes)],
                        ["Cost to embed", fmtCost(s.costMicroUSD)],
                        ["Read", s.kind === "page" || s.kind === "git" ? (s.every ? everyName[s.every] : "When you refresh it") : s.kind === "dir" ? "Every 5 minutes" : s.kind === "collection" ? "As records are saved and deleted" : ""],
                        ["Last read", s.refreshed ? ai.when(s.refreshed, false) : ""],
                        ["Next read", s.next ? ai.when(s.next, false) : ""],
                        ["Added", ai.when(s.created, false)]);
                },
                footer: (close) => [ai.closeButton(close), () => {
                    const s = sourceNamed(sourceName);
                    if (!s) return null;
                    return [
                        t.button({ type: "button", className: "btn transparent danger", onclick: () => app.modals.confirm(
                            `Take ${s.name} out of the bucket, with its ${count(s.documents, "document")}? ${s.kind === "collection" ? "The collection's own records stay." : "To have it back, add it again."}`,
                            () => act(async () => { await send("/remove", { bucket: name, sources: [s.name] }); close(); })) }, t.span({ className: "txt" }, "Remove")),
                        s.kind === "file" || s.kind === "zip" ? t.button({ type: "button", className: "btn secondary", onclick: () => { close(); newVersion(s); } }, t.span({ className: "txt" }, "New version")) : null,
                        refreshes[s.kind] ? t.button({ type: "button", className: "btn secondary", disabled: s.status === "reading", ariaDescription: app.attrs.tooltip(refreshes[s.kind]),
                            onclick: () => act(async () => { await send("/refresh", { bucket: name, source: s.name }); app.toasts.success(`Reading ${s.name} again.`); }) },
                            t.span({ className: "txt" }, "Refresh")) : null];
                }],
            });
        }

        // ---- The bucket's settings

        function openSettings() {
            const b = data.bucket;
            const MB = 1 << 20;
            const start = { title: b.title, description: b.description, maxDocuments: String(b.maxDocuments), maxMB: String(+(b.maxBytes / MB).toFixed(2)) };
            const state = store({ ...start, saving: false, error: "" });
            ai.modal({
                title: "Bucket settings", busy: () => state.saving,
                onsubmit: async (close) => {
                    // only what changed is sent, so what someone else changed meanwhile stays
                    const next = { name };
                    if (state.title !== start.title) next.title = state.title.trim();
                    if (state.description !== start.description) next.description = state.description.trim();
                    if (state.maxDocuments !== start.maxDocuments) next.maxDocuments = Number(state.maxDocuments);
                    if (state.maxMB !== start.maxMB) next.maxBytes = Math.round(Number(state.maxMB) * MB);
                    Object.assign(state, { saving: true, error: "" });
                    try {
                        data.bucket = await send("/update", next);
                        state.saving = false;
                        close();
                        app.toasts.success("Saved.");
                    } catch (err) {
                        Object.assign(state, { saving: false, error: errText(err) });
                    }
                },
                body: () => t.div({ className: "grid" },
                    t.div({ className: "col-lg-12" }, field("Title", bound(state, "title"))),
                    t.div({ className: "col-lg-12" }, field("What belongs in it", bound(state, "description"))),
                    t.div({ className: "col-md-6" }, field("Most documents", bound(state, "maxDocuments", { type: "number", min: 0, step: 1, required: true }), "0 is no limit.")),
                    t.div({ className: "col-md-6" }, field("Most text (MB)", bound(state, "maxMB", { type: "number", min: 0, step: "any", required: true }), "0 is no limit.")),
                    () => (state.error ? t.div({ className: "col-lg-12 txt-danger" }, state.error) : null)),
                footer: (close, id) => [
                    ai.closeButton(close, "Cancel", () => state.saving),
                    t.button({ type: "button", className: "btn transparent danger", onclick: () => app.modals.confirm(
                        `Delete the bucket ${name} and everything in it (${count(b.sources, "source")}, ${count(b.documents, "document")})? This can't be undone. Apps that search it will find nothing until it's filled again.`,
                        async () => {
                            try {
                                await send("/delete", { name });
                                close();
                                window.location.hash = "#/ai/search";
                            } catch (err) {
                                app.toasts.error(errText(err));
                            }
                        }) }, t.span({ className: "txt" }, "Delete bucket")),
                    ai.submitButton(id, "Save", () => state.saving)],
            });
        }

        // ---- The tabs

        const add = () => addSource(name, title(), () => data.sources, live.again);

        const sourcesTab = () => t.div(null, () => {
            const b = data.bucket;
            if (!data.sources.length) return ai.empty("Nothing in this bucket yet.", button("ri-add-line", "Add source", add, "sm"));
            return t.div(null, t.table({ className: "responsive-table" },
                t.thead(null, t.tr(null, t.th(null, "Source"), t.th({ className: "search-num" }, "Documents"), t.th({ className: "search-num" }, "Size"), t.th(null, "Status"), t.th({ className: "col-meta" }))),
                t.tbody(null, ...data.sources.map((s) => ai.row(() => sourcePanel(s.name),
                    t.td({ "html-data-name": "Source" }, t.div({ className: "flex flex-nowrap gap-10" }, t.i({ className: `${kindIcon[s.kind] || "ri-file-line"} txt-hint`, ariaHidden: true }),
                        t.div(null, t.div({ className: "search-name" }, s.name), t.div({ className: "txt-hint txt-sm" }, kindName[s.kind] || s.kind)))),
                    t.td({ "html-data-name": "Documents", className: "search-num" }, s.documents.toLocaleString("en-US")),
                    t.td({ "html-data-name": "Size", className: "search-num" }, fmtBytes(s.bytes)),
                    t.td({ "html-data-name": "Status" }, stateLabel(sourceState(s, data.model))))))),
                t.p({ className: "txt-hint txt-sm" }, `${count(b.sources, "source")}, ${count(b.documents, "document")}, ${count(b.chunks, "chunk")}, ${fmtBytes(b.bytes)}`));
        });

        const PER_PAGE = 100;
        const documentsTab = () => t.div(null,
            t.div({ className: "grid sm m-b-sm" },
                t.div({ className: "col-md-6" }, field("Source", pick(() => [{ value: "", label: "Every source" }, ...data.sources.map((s) => ({ value: s.name }))], () => data.source, (v) => show("documents", v)))),
                t.div({ className: "col-md-6" }, field("Name", t.input({ type: "search", placeholder: "Part of a name", value: () => data.find, oninput: (e) => Object.assign(data, { find: e.target.value, page: 0 }) })))),
            () => {
                if (!data.documents) return ai.loader();
                const q = data.find.trim().toLowerCase();
                const all = data.documents.filter((d) => !q || d.name.toLowerCase().includes(q));
                if (!all.length) return ai.empty(q ? "No documents match." : "No documents.");
                const last = Math.ceil(all.length / PER_PAGE) - 1, page = Math.min(data.page, last);
                return t.div(null, t.table({ className: "responsive-table" },
                    t.thead(null, t.tr(null, t.th(null, "Document"), t.th({ className: "search-num" }, "Chunks"), t.th({ className: "search-num" }, "Size"), t.th(null, "Status"), t.th({ className: "col-meta" }))),
                    t.tbody(null, ...all.slice(page * PER_PAGE, (page + 1) * PER_PAGE).map((d) => ai.row(() => openDocument({ bucket: name, source: d.source, name: d.name }),
                        t.td({ "html-data-name": "Document" }, t.div({ className: "search-name" }, d.name), !data.source && d.source !== d.name ? t.div({ className: "txt-hint txt-sm search-name" }, d.source) : null),
                        t.td({ "html-data-name": "Chunks", className: "search-num" }, d.chunks.toLocaleString("en-US")),
                        t.td({ "html-data-name": "Size", className: "search-num" }, fmtBytes(d.size)),
                        t.td({ "html-data-name": "Status" }, stateLabel(documentState(d, data.model))))))),
                    t.div({ className: "flex gap-10 m-t-sm" }, t.span({ className: "txt-hint txt-sm m-r-auto" }, count(all.length, "document")),
                        last > 0 ? [
                            t.button({ type: "button", className: "btn sm secondary", disabled: page === 0, onclick: () => (data.page = page - 1) }, t.span({ className: "txt" }, "Previous")),
                            t.span({ className: "txt-sm" }, `${page + 1} of ${last + 1}`),
                            t.button({ type: "button", className: "btn sm secondary", disabled: page === last, onclick: () => (data.page = page + 1) }, t.span({ className: "txt" }, "Next"))] : null));
            });

        const tryLink = (icon, label, tab) => t.a({ className: "btn transparent secondary circle", ariaLabel: app.attrs.tooltip(label), href: tryHref(tab, [name]) }, t.i({ className: icon, ariaHidden: true }));
        return ai.page({
            title: name, onunmount: live.stop, crumbs: [t.a({ href: "#/ai/search" }, "Search"), title],
            secondary: [
                t.button({ type: "button", className: "btn transparent secondary circle", ariaLabel: app.attrs.tooltip("Bucket settings"), disabled: () => !data.bucket, onclick: openSettings }, t.i({ className: "ri-settings-3-line", ariaHidden: true })),
                tryLink("ri-search-line", "Try a search in this bucket", "search"), tryLink("ri-chat-3-line", "Chat with this bucket", "chat"),
                app.components.refreshButton({ onclick: live.again })],
            primary: [t.button({ type: "button", className: "btn", disabled: () => !data.bucket, onclick: add }, t.i({ className: "ri-add-line", ariaHidden: true }), t.span({ className: "txt" }, "Add source"))],
        },
            () => (data.bucket?.description ? t.p({ className: "m-t-0 txt-hint" }, data.bucket.owner ? `${data.bucket.owner} wants: ` : "", data.bucket.description) : null),
            noEmbedModels,
            () => (data.replacing ? t.p({ className: "txt-hint", ariaLive: "polite" }, t.span({ className: "loader sm m-r-5" }), data.replacing) : null),
            tabs([["sources", "Sources"], ["documents", "Documents"]], () => data.tab, (tab) => show(tab)),
            // loaded, not bucket: following along would draw the tab again, and take the focus from its search field
            () => (data.error ? alertBox("danger", data.error) : !data.loaded ? ai.loader() : data.tab === "documents" ? documentsTab() : sourcesTab()));
    });

    // ---- Try it: a search, and a chat (RAG), of the same buckets

    const remembered = (key, fallback) => { try { return localStorage.getItem(key) || fallback; } catch (_) { return fallback; } };
    const remember = (key, v) => { try { localStorage.setItem(key, v); } catch (_) {} };

    // streamText calls llm.text/v1's stream operation and hands each piece to onText; it resolves to the final result
    async function streamText(body, onText, signal) {
        const res = await fetch(app.pb.buildURL("/api/_c/llm.text/v1/stream"), {
            method: "POST", signal, body: JSON.stringify(body),
            headers: { Authorization: app.pb.authStore.token, "Content-Type": "application/json", Accept: "text/event-stream" },
        });
        if (!res.ok) {
            const b = await res.json().catch(() => ({}));
            throw new Error(b.message || res.statusText);
        }
        const reader = res.body.getReader();
        const dec = new TextDecoder();
        let buf = "", result = null;
        for (;;) {
            const { value, done } = await reader.read();
            if (done) break;
            buf += dec.decode(value, { stream: true });
            let i;
            while ((i = buf.indexOf("\n\n")) >= 0) {
                const block = buf.slice(0, i);
                buf = buf.slice(i + 2);
                let event = "", data = "";
                for (const line of block.split("\n")) {
                    if (line.startsWith("event:")) event = line.slice(6).trim();
                    else if (line.startsWith("data:")) data += line.slice(5).trim();
                }
                if (!data) continue;
                const msg = JSON.parse(data);
                if (event === "error") throw new Error(msg.message || "the model failed");
                if (msg.done) result = msg.result;
                else if (msg.text) onText(msg.text);
            }
        }
        return result;
    }

    // markdown turns a model's answer into safe HTML: everything escaped first, then headings, lists, code, bold,
    // italics and [n] citations
    function markdown(src) {
        const esc = (x) => x.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
        const inline = (x) => esc(x)
            .replace(/`([^`]+)`/g, "<code>$1</code>")
            .replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>")
            .replace(/(^|[^*])\*([^*\s][^*]*)\*/g, "$1<em>$2</em>")
            .replace(/\[(\d+)\]/g, '<span class="label sm">$1</span>');
        const out = [];
        let list = null, code = null;
        const close = () => { if (list) { out.push(`</${list}>`); list = null; } };
        for (const line of src.split("\n")) {
            if (code !== null) {
                if (line.trim().startsWith("```")) { out.push("<pre>" + esc(code.join("\n")) + "</pre>"); code = null; } else code.push(line);
                continue;
            }
            if (line.trim().startsWith("```")) { close(); code = []; continue; }
            let m;
            if ((m = line.match(/^(#{1,6})\s+(.*)/))) { close(); out.push(`<div class="txt-bold m-t-sm">${inline(m[2])}</div>`); continue; }
            if ((m = line.match(/^\s*[-*]\s+(.*)/)) || (m = line.match(/^\s*\d+[.)]\s+(.*)/))) {
                const tag = /^\s*\d/.test(line) ? "ol" : "ul";
                if (list !== tag) { close(); out.push(`<${tag} style="margin: 4px 0 4px 20px">`); list = tag; }
                out.push(`<li>${inline(m[1])}</li>`);
                continue;
            }
            close();
            out.push(line.trim() ? `<div>${inline(line)}</div>` : '<div style="height: 8px"></div>');
        }
        close();
        if (code !== null) out.push("<pre>" + esc(code.join("\n")) + "</pre>");
        return out.join("");
    }

    const askSystem = "You answer questions about the user's own content, using the numbered passages given after each question. " +
        "Cite the passages you use by number, like [1]. If the passages don't answer the question, say so plainly instead of guessing.";

    // passage is one piece of a document that was found. number is how an answer cites it, note what's said at its end.
    function passage({ bucket, source, document: name, heading, text: content, record, url }, { number, note } = {}) {
        return t.div({ className: "search-passage" },
            t.div({ className: "flex flex-wrap gap-5" },
                number ? t.strong(null, `[${number}]`) : null,
                t.a({ className: "label", href: bucketHref(bucket) }, bucket),
                source && source !== name ? t.span({ className: "txt-hint search-name" }, source + " ›") : null,
                source ? t.button({ type: "button", className: "link-primary search-name", onclick: () => openDocument({ bucket, source, name }) }, name) : t.strong({ className: "search-name" }, name),
                heading ? t.span({ className: "txt-hint" }, "› " + heading) : null,
                note ? t.span({ className: "m-l-auto txt-hint txt-sm" }, note) : null),
            t.pre(null, content),
            record || url ? t.div({ className: "flex gap-10 txt-sm m-t-5" },
                record ? t.a({ href: recordHref(record) }, "Open the record") : null,
                url ? t.a({ href: url, target: "_blank", rel: "noopener noreferrer" }, "Where it's published") : null) : null);
    }

    app.routes.superuserOnly("#/ai/try", (route) => {
        const data = store({ tab: route.query.tab?.[0] === "chat" ? "chat" : "search", buckets: [], picked: (route.query.buckets?.[0] || "").split(",").filter(Boolean),
            query: "", searching: "", results: null, random: false, error: "",
            model: "", question: "", turns: [], asking: false });
        let abort = null;

        loadModels(embed, "llm.embed/v1");
        loadModels(text, "llm.text/v1").then(() => {
            const saved = remembered("pocketone.search.askModel", "");
            data.model = text.models.some((m) => m.id === saved) ? saved : text.models[0]?.id || "";
        });
        send("/buckets").then((l) => {
            data.buckets = l.buckets;
            data.picked = data.picked.filter((n) => l.buckets.some((b) => b.name === n));
        }).catch((err) => app.checkApiError(err));

        const address = () => app.utils.replaceHashQueryParams({ tab: data.tab === "chat" ? "chat" : "", buckets: data.picked.join(",") });
        // the chosen buckets, none meaning all of them
        const chip = (label, active, onclick) => t.button({ type: "button", ariaPressed: () => String(active()), className: () => `btn sm ${active() ? "" : "secondary"}`, onclick: () => { onclick(); address(); } },
            t.span({ className: "txt" }, label));
        const bucketPicker = () => t.div({ className: "flex flex-wrap gap-5 m-b-sm" }, t.span({ className: "txt-hint txt-sm" }, "In"), () => [
            chip("All buckets", () => !data.picked.length, () => (data.picked = [])),
            ...data.buckets.map((b) => chip(b.title || b.name, () => data.picked.includes(b.name),
                () => (data.picked = data.picked.includes(b.name) ? data.picked.filter((x) => x !== b.name) : [...data.picked, b.name])))]);

        // ---- Search: the passages, best first, or some picked at random

        async function search(random) {
            if (data.searching || (!random && !data.query.trim())) return;
            Object.assign(data, { searching: random ? "random" : "search", error: "" });
            try {
                data.results = random ? await send("/sample", { buckets: [...data.picked], count: 5 })
                    : await send("/search", { buckets: [...data.picked], query: data.query, limit: 10 });
                data.random = random;
            } catch (err) {
                Object.assign(data, { results: null, error: errText(err) });
            }
            data.searching = "";
        }

        const searchTab = () => t.div(null,
            t.p({ className: "m-t-0 txt-hint" }, "See what your app gets from ", t.code(null, "$llm.search"), " and ", t.code(null, "enrich"),
                ": the passages that match best, by meaning (your embedding model) and by words together."),
            noEmbedModels,
            bucketPicker(),
            t.form({ className: "flex gap-10 m-b-base", onsubmit: (e) => { e.preventDefault(); search(false); } },
                t.div({ className: "field flex-fill", style: "width:0" }, t.input({ type: "search", ariaLabel: "Search", placeholder: "A question or a few words", autofocus: true,
                    value: () => data.query, oninput: (e) => (data.query = e.target.value) })),
                t.button({ type: "submit", className: () => `btn ${data.searching === "search" ? "loading" : ""}`, disabled: () => !!data.searching }, t.span({ className: "txt" }, "Search")),
                t.button({ type: "button", className: () => `btn secondary ${data.searching === "random" ? "loading" : ""}`, disabled: () => !!data.searching, onclick: () => search(true) },
                    t.span({ className: "txt" }, "Random passages"))),
            () => {
                if (data.error) return alertBox("danger", data.error);
                const r = data.results;
                if (!r) return null;
                if (!r.results.length) return ai.empty(data.random ? "There's nothing in these buckets yet." : "No matches.");
                return t.div(null,
                    t.p({ className: "txt-hint txt-sm" }, data.random ? "Picked at random, in no order. Nothing is embedded, so it's free."
                        : (r.model ? `By meaning, with ${r.model}, and by keywords` : "By keywords") + (r.usage?.costMicroUSD ? `. The query cost ${fmtCost(r.usage.costMicroUSD)}` : "") + "."),
                    ...r.results.map((x) => passage(x, { note: `lines ${x.startLine}–${x.endLine}` + (data.random ? "" : `, score ${x.score.toFixed(4)}`) })));
            });

        // ---- Chat: questions answered from the buckets

        async function askModel() {
            const question = data.question.trim();
            if (!question || data.asking) return;
            const history = data.turns.filter((x) => x.answer && !x.error).flatMap((x) => [{ role: "user", content: x.question }, { role: "assistant", content: x.answer }]);
            const at = data.turns.length;
            data.turns = [...data.turns, { question, answer: "", passages: [], error: "", cost: 0 }];
            const set = (changes) => (data.turns = data.turns.map((x, j) => (j === at ? { ...x, ...changes } : x)));
            Object.assign(data, { question: "", asking: true });
            const mine = (abort = new AbortController());
            let answer = "";
            try {
                const result = await streamText({
                    model: data.model, system: askSystem, messages: [...history, { role: "user", content: question }],
                    enrich: { buckets: data.picked.length ? [...data.picked] : data.buckets.map((b) => b.name), limit: 6 },
                }, (piece) => { answer += piece; set({ answer }); }, mine.signal);
                set({ answer: result?.text || answer, passages: result?.passages || [], cost: result?.usage?.costMicroUSD || 0 });
            } catch (err) {
                if (mine.signal.aborted) return; // a new conversation, or the page was left
                set({ error: errText(err) });
            }
            data.asking = false;
        }
        function restart() {
            abort?.abort();
            Object.assign(data, { turns: [], asking: false });
        }

        const turn = (x) => t.div({ className: "search-turn" },
            t.div({ className: "txt-bold m-b-5" }, x.question),
            x.answer ? t.div({ className: "search-answer", innerHTML: markdown(x.answer) }) : x.error ? null : t.span({ className: "loader sm" }),
            x.error ? alertBox("danger", x.error) : null,
            x.passages.length ? t.details(null,
                t.summary(null, `From ${count(x.passages.length, "passage")}` + (x.cost ? `, ${fmtCost(x.cost)}` : "")),
                ...x.passages.map((p, i) => passage({ bucket: p.index, document: p.title || p.id, heading: p.heading, text: p.text, record: p.record, url: p.url }, { number: i + 1 }))) : null);

        const chatTab = () => t.div(null,
            t.p({ className: "m-t-0 txt-hint" }, "See how a model answers from your buckets, as your pages would call it: ", t.code(null, "$llm.text"), " with ", t.code(null, "enrich"),
                ". Each question runs a search, and the answer cites the passages it finds."),
            () => noEmbedModels() || noModels(text, "text", "A chat needs one to answer with."),
            bucketPicker(),
            () => (text.models.length ? t.div({ className: "m-b-base" }, field("Answered by", pick(() => text.models.map((m) => ({ value: m.id, label: m.name || m.id })), () => data.model,
                (v) => { data.model = v; remember("pocketone.search.askModel", v); }))) : null),
            t.div({ ariaLive: "polite" }, () => data.turns.map(turn)),
            t.form({ className: "flex gap-10", onsubmit: (e) => { e.preventDefault(); askModel(); } },
                t.div({ className: "field flex-fill", style: "width:0" }, t.textarea({ rows: 2, ariaLabel: "Question", placeholder: () => (data.turns.length ? "A follow-up" : "Ask anything about what's in your buckets"),
                    value: () => data.question, oninput: (e) => (data.question = e.target.value),
                    onkeydown: (e) => { if (e.key === "Enter" && !e.shiftKey && !e.isComposing) { e.preventDefault(); askModel(); } } })),
                t.button({ type: "submit", className: () => `btn ${data.asking ? "loading" : ""}`, disabled: () => data.asking || !data.model || !data.buckets.length }, t.span({ className: "txt" }, "Ask"))),
            () => (data.turns.length ? t.div({ className: "m-t-sm" }, button("ri-chat-new-line", "New conversation", restart, "sm transparent secondary")) : null));

        return ai.page({ title: "Try it", onunmount: () => abort?.abort() },
            tabs([["search", "Search"], ["chat", "Chat"]], () => data.tab, (tab) => { data.tab = tab; address(); }),
            () => (data.tab === "chat" ? chatTab() : searchTab()));
    });
})();

// API tokens screen for the PocketBase dashboard (Settings → Extensions → API tokens). Loaded as a UI
// extension (/_/extensions/api-tokens/main.js); settings/v1's script puts the page around it. A thin view over the
// extension's token API (/api/_c/api-tokens/v1).
(() => {
    function api(path, method = "GET", body) {
        return app.pb.send("/api/_c/api-tokens/v1" + path, { method, body, requestKey: null });
    }

    // covers: whether full reaches every request read does. An app can register "notes" for POST only beside a
    // "notes:read". Scopes matched by a function carry no paths, so they never count as covered.
    const covers = (full, read) => !!read.paths?.length
        && read.paths.every((p) => full.paths?.some((q) => p.startsWith(q)))
        && (!full.methods?.length || (!!read.methods?.length && read.methods.every((m) => full.methods.includes(m))));

    // reads: whether a scope only reads, by its name or its methods
    const reads = (s) => s.name.endsWith(":read") || (!!s.methods?.length && s.methods.every((m) => m === "GET" || m === "HEAD"));

    // rowsOf groups the scopes into one row per thing they reach, each with the scope that only reads (R) and the one that does the rest (W): "notes"
    // and "notes:read" are one row with both, when the first covers the second. Otherwise, or when
    // either takes values ("notes:read" for all beside "notes=abc"), each has its own row and both can be chosen. A
    // pair that reaches the same with the same explanation only reads. Only scopes the owner's collection may hold.
    // Sorted by title.
    function rowsOf(scopes, collection) {
        const held = scopes.filter((s) => !s.collections?.length || s.collections.includes(collection));
        const byName = Object.fromEntries(held.map((s) => [s.name, s]));
        const paired = (full, read) => full && read && !full.values && !read.values && covers(full, read);
        const same = (full, read) => read.description === full.description && covers(read, full);
        const rows = [];
        for (const s of held) {
            if (s.name.endsWith(":read") && paired(byName[s.name.slice(0, -5)], s)) continue; // listed with its partner
            const read = byName[s.name + ":read"];
            const row = { name: s.name, title: s.title || s.name };
            if (!paired(s, read)) row[reads(s) ? "R" : "W"] = s;
            else if (same(s, read)) row.R = read;
            else Object.assign(row, { R: read, W: s });
            rows.push(row);
        }
        return rows.sort((a, b) => a.title.localeCompare(b.title) || a.name.localeCompare(b.name));
    }

    const NONE = "-"; // the "No access" choice

    // the drop-down's color by level: blue to read, green for the rest, the usual gray for no access
    const tint = (color) => `--inputColor:var(${color});--inputFocusColor:var(${color})`;
    const TINTS = { R: tint("--surfaceInfoColor"), W: tint("--surfaceSuccessColor") };

    // The parts of the app a contract's scopes are about, by the start of its address. The app's own scopes go first.
    const GROUPS = [["Billing", /^billing/], ["Mail", /^(bulk)?mail/], ["AI", /^llm/], ["App and server", /^/]];

    // grouped puts the rows under what they're about, leaving out the empty groups
    function grouped(rows) {
        const of = (row) => {
            const path = (row.W || row.R).paths?.find((p) => p.startsWith("/api/_c/"));
            return path ? GROUPS.find(([, starts]) => starts.test(path.slice(8)))[0] : "This app";
        };
        return ["This app", ...GROUPS.map(([label]) => label)]
            .map((label) => ({ label, rows: rows.filter((r) => of(r) === label) }))
            .filter((g) => g.rows.length);
    }

    // named is a token's scope in words: "settings:read" is "Extension settings (read only)"
    function named(scopes, held) {
        const [name, value] = held.split(/=(.*)/);
        const s = scopes.find((x) => x.name === name);
        const title = s?.title ? s.title + (reads(s) ? " (read only)" : "") : name;
        return { held, title: value ? `${title}: ${value}` : title, description: s?.description || "" };
    }

    const nameOf = (tok) => tok.name || tok.prefix + "…";
    const ownerOf = (tok) => tok.ownerEmail || tok.owner;
    const when = (v, never) => (v ? app.components.formattedDate({ value: v }) : t.span({ className: "txt-hint" }, never));

    function show(modal) {
        document.body.appendChild(modal);
        app.modals.open(modal);
    }

    // One token
    // ---------------------------------------------------------------

    function openToken({ tok, scopes, done }) {
        const row = (label, ...value) => t.tr({}, t.th({ className: "min-width txt-hint" }, label), t.td({}, ...value));

        function revoke() {
            const which = [tok.name ? `"${tok.name}" (${tok.prefix}…)` : tok.prefix + "…", " of ", ownerOf(tok)].join("");
            app.modals.confirm(`Revoke the token ${which}? Anything using it stops working. This can't be undone.`, async () => {
                try {
                    await api("/" + tok.id, "DELETE");
                } catch (err) {
                    app.checkApiError(err);
                    return;
                }
                app.toasts.success("Revoked the token.");
                app.modals.close(modal);
                done();
            }, null, { yesButton: "Revoke", noButton: "Cancel" });
        }

        const modal = t.div({ pbEvent: "apiTokenModal", className: "modal popup", onafterclose: (el) => el?.remove() },
            t.header({ className: "modal-header" }, t.h6({}, nameOf(tok))),
            t.div({ className: "modal-content" },
                t.table({ className: "record-preview-table" }, t.tbody({},
                    row("Starts with", t.span({ className: "txt-code" }, tok.prefix + "…")),
                    row("Acts as", ownerOf(tok), t.span({ className: "txt-hint" }, " in " + tok.ownerCollection)),
                    tok.clientId ? row("Made for the app", t.span({ className: "txt-code" }, tok.clientId)) : null,
                    tok.audience ? row("Works only at", t.span({ className: "txt-code" }, tok.audience)) : null,
                    row("Can do", ...(tok.scopes.length ? tok.scopes.map((s) => {
                        const words = named(scopes, s);
                        return t.div({ className: "m-b-5" },
                            t.div({}, words.title, words.title === s ? null : t.span({ className: "txt-hint txt-sm txt-code" }, " " + s)),
                            words.description ? t.div({ className: "txt-hint txt-sm" }, words.description) : null);
                    }) : ["Everything its owner can do"])),
                    row("Last used", when(tok.lastUsed, "Never"), tok.lastUsed && tok.lastIp ? t.div({ className: "txt-hint txt-sm" }, "from " + tok.lastIp) : null),
                    row("Expires", when(tok.expires, "Never")),
                    row("Created", when(tok.created, "")))),
                t.p({ className: "txt-hint" }, "The token itself was shown once, when it was made. If it's lost, make a new one and revoke this one.")),
            t.footer({ className: "modal-footer" },
                t.button({ type: "button", className: "btn transparent m-r-auto", onclick: () => app.modals.close(modal) }, t.span({ className: "txt" }, "Close")),
                t.button({ type: "button", className: "btn danger", onclick: revoke }, t.span({ className: "txt" }, "Revoke"))));
        show(modal);
    }

    // A new token
    // ---------------------------------------------------------------

    function openNew({ scopes, collections, done }) {
        const id = "api_token_" + app.utils.randomString();
        const mine = collections.includes("_superusers");
        const data = store({
            created: null, // { token, record } once it's made: the only time the secret is there
            saving: false,
            form: {
                name: "", days: "", ownerCollection: mine ? "_superusers" : collections[0], owner: "",
                full: false, // everything the owner can do, instead of the levels chosen
                levels: {}, // row name → "R" or "W" (missing or "": no access)
                values: {}, // scope that takes values → the "only these" text (empty: every value)
            },
        });
        const untouched = JSON.stringify(data.form);
        let closing = false;

        // chosen: the scopes chosen, of those the owner's collection may hold
        const chosen = () => rowsOf(scopes, data.form.ownerCollection).flatMap((r) => r[data.form.levels[r.name]] || []);

        // tokenScopes: the chosen scopes, each either bare (every value) or one "name=value" per value typed
        const tokenScopes = () => chosen().flatMap((s) => {
            const vals = s.values ? (data.form.values[s.name] || "").split(/[\s,]+/).filter(Boolean) : [];
            return vals.length ? vals.map((v) => s.name + "=" + v) : [s.name];
        });

        async function create() {
            if (data.saving) return;
            const f = data.form;
            const owner = f.owner.trim();
            const ttl = Math.round(Number(f.days) * 86400);
            const held = f.full ? [] : tokenScopes();
            let problem = "";
            if (f.days && !(ttl > 0)) problem = "Enter how many days the token should last, or leave it empty for one that never expires.";
            else if (!owner && f.ownerCollection !== "_superusers") problem = "Enter the account's email or id.";
            else if (!f.full && !held.length) problem = "Choose what the token can do, or give it full rights.";
            if (problem) {
                app.toasts.error(problem);
                return;
            }
            data.saving = true;
            try {
                data.created = await api("", "POST", { name: f.name.trim(), scopes: held, ttl: ttl || 0, ownerCollection: owner ? f.ownerCollection : "", owner });
                done();
            } catch (err) {
                app.checkApiError(err);
            }
            data.saving = false;
        }

        function scopeRow(row) {
            const level = () => data.form.levels[row.name] || "";
            const scope = () => row[level()];
            const choices = [{ value: NONE, label: "No access" }];
            if (row.R) choices.push({ value: "R", label: "Read only" });
            if (row.W) choices.push({ value: "W", label: row.R ? "Full access" : "Allow" });
            const rowId = `${id}_${row.name}`;
            const takes = [row.R, row.W].find((s) => s?.values);
            return t.div({ rid: row.name, className: () => `list-item ${level() ? "active" : ""}` },
                t.div({ style: "flex:1;min-width:0" },
                    t.strong({}, row.title),
                    row.title === row.name ? null : t.span({ className: "txt-hint txt-code txt-sm m-l-5" }, row.name),
                    t.div({ className: "txt-hint" }, () => (scope() || row.W || row.R).description),
                    // a scope that takes values: optionally limit it to some
                    takes ? t.div({ className: "field m-t-10", hidden: () => !scope()?.values },
                        t.label({ htmlFor: rowId + "_only" }, `Only these (${takes.values.description || "values"})`),
                        t.input({ id: rowId + "_only", type: "text", autocomplete: "off", placeholder: "Every one. Or list some, separated by commas",
                            value: () => data.form.values[takes.name] || "",
                            oninput: (e) => (data.form.values[takes.name] = e.target.value) })) : null),
                t.div({ className: "field", style: () => `width:160px;flex-shrink:0;${TINTS[level()] || ""}`, role: "group", ariaLabel: `Access to ${row.title}` },
                    app.components.select({ required: true, options: choices, value: () => level() || NONE,
                        onchange: (sel) => {
                            const v = sel?.[0]?.value === NONE ? "" : sel?.[0]?.value;
                            if (v !== undefined && v !== level()) data.form.levels[row.name] = v;
                        } })));
        }

        const drawForm = () => t.form({ id, className: "grid", autocomplete: "off", inert: () => data.saving, onsubmit: (e) => { e.preventDefault(); create(); } },
            t.div({ className: "col-lg-6" }, t.div({ className: "field required" },
                t.label({ htmlFor: id + "_name" }, "Name"),
                t.input({ id: id + "_name", type: "text", required: true, maxLength: 200, placeholder: "ci", value: () => data.form.name, oninput: (e) => (data.form.name = e.target.value) }))),
            t.div({ className: "col-lg-6" }, t.div({ className: "field" },
                t.label({ htmlFor: id + "_days" }, "Expires in days"),
                t.input({ id: id + "_days", type: "number", min: 0, step: "any", placeholder: "Never", value: () => data.form.days, oninput: (e) => (data.form.days = e.target.value) }))),
            t.div({ className: "col-lg-6" }, t.div({ className: () => `field ${data.form.ownerCollection === "_superusers" ? "" : "required"}` },
                t.label({ htmlFor: id + "_owner" }, "Acts as"),
                t.input({ id: id + "_owner", type: "text", required: () => data.form.ownerCollection !== "_superusers",
                    placeholder: () => (data.form.ownerCollection === "_superusers" ? "You" : "Email or id"),
                    value: () => data.form.owner, oninput: (e) => (data.form.owner = e.target.value) })),
                t.div({ className: "field-help" }, "An account's email or id.", mine ? " Empty for you." : "")),
            t.div({ className: "col-lg-6" }, t.div({ className: "field" },
                t.label({ htmlFor: id + "_collection" }, "In the collection"),
                app.components.select({ id: id + "_collection", required: true, options: collections.map((c) => ({ value: c, label: c })), value: () => data.form.ownerCollection,
                    onchange: (sel) => { if (sel?.[0]) data.form.ownerCollection = sel[0].value; } }))),
            t.div({ className: "col-lg-12" }, t.div({ className: "field" },
                t.input({ id: id + "_full", type: "checkbox", className: "switch", checked: () => data.form.full, onchange: (e) => (data.form.full = e.target.checked) }),
                t.label({ htmlFor: id + "_full" }, t.span({ className: "txt" }, "Everything its owner can do")))),
            t.div({ className: "col-lg-12", hidden: () => data.form.full },
                t.p({ className: "m-t-0 m-b-sm" }, t.strong({}, "What can it do?"), " ",
                    t.span({ className: "txt-hint" }, () => `${chosen().length || "Nothing"} chosen. The token can do only what you choose.`)),
                () => grouped(rowsOf(scopes, data.form.ownerCollection)).map((g) => t.div({ rid: g.label, className: "m-b-base" },
                    t.p({ className: "txt-hint m-b-5" }, g.label),
                    t.div({ className: "list" }, ...g.rows.map(scopeRow))))));

        const drawSecret = () => t.div({},
            t.div({ className: "alert warning m-b-base" }, t.div({ className: "content" },
                t.p({}, t.strong({}, "Copy the new token now. "), "It won't be shown again."))),
            t.div({ className: "flex gap-10 m-b-base" },
                t.code({ style: "word-break:break-all;flex:1" }, data.created.token),
                app.components.copyButton(data.created.token)),
            t.p({}, "It acts as ", t.strong({}, ownerOf(data.created.record)), ". Send it with each request, in the header ",
                t.code({}, "Authorization: Bearer pbt_…"), "."));

        const modal = t.div(
            {
                pbEvent: "apiTokenNewModal",
                className: "modal popup lg manual", // a click beside it mustn't lose the secret
                onbeforeclose: (_, forced) => {
                    if (data.saving) return false;
                    if (forced || closing || data.created || JSON.stringify(data.form) === untouched) return true;
                    return new Promise((r) => app.modals.confirm("You have unsaved changes. Do you really want to close the panel?", () => r(true), () => r(false)));
                },
                onafterclose: (el) => {
                    data.created = null;
                    el?.remove();
                },
            },
            t.header({ className: "modal-header" }, t.h6({}, "New token")),
            t.div({ className: "modal-content" }, () => (data.created ? drawSecret() : drawForm())),
            t.footer({ className: "modal-footer" },
                () => data.created
                    ? t.button({ type: "button", className: "btn m-l-auto", onclick: () => app.modals.close(modal) }, t.span({ className: "txt" }, "I've copied it"))
                    : [
                        t.button({ type: "button", className: "btn transparent m-r-auto", disabled: () => data.saving, onclick: () => app.modals.close(modal) },
                            t.span({ className: "txt" }, "Cancel")),
                        t.button({ "html-form": id, type: "submit", className: () => `btn expanded ${data.saving ? "loading" : ""}`, disabled: () => data.saving },
                            t.span({ className: "txt" }, "Create token")),
                    ]));
        show(modal);
    }

    // The page
    // ---------------------------------------------------------------

    function draw() {
        const data = store({ loading: true, failed: false, items: [], scopes: [], collections: [] });

        async function load() {
            try {
                const [list, sc] = await Promise.all([api(""), api("/scopes")]);
                data.items = list.items;
                data.scopes = sc.scopes;
                data.collections = sc.collections;
                data.failed = false;
            } catch (err) {
                data.failed = true;
                app.checkApiError(err);
            }
            data.loading = false;
        }

        // some names the first few things a token can do
        function some(tok) {
            const can = tok.scopes.map((s) => named(data.scopes, s).title);
            return can.length > 3 ? `${can.slice(0, 2).join(", ")} and ${can.length - 2} more` : can.join(", ");
        }

        const open = (tok) => openToken({ tok, scopes: data.scopes, done: load });

        load();
        return t.div({ pbEvent: "apiTokensPage" },
            t.div({ className: "flex m-b-sm" },
                t.p({ className: "txt-hint m-0", style: "flex:1" },
                    "Keys for scripts, CI and deploys. A token acts as the account it belongs to, in full or only for what you choose."),
                t.button({ type: "button", className: "btn sm", disabled: () => data.loading || data.failed,
                    onclick: () => openNew({ scopes: data.scopes, collections: data.collections, done: load }) },
                    t.i({ className: "ri-add-line", ariaHidden: true }), t.span({ className: "txt" }, "New token"))),
            () => {
                if (data.loading) return t.div({ className: "block txt-center" }, t.span({ className: "loader" }));
                if (data.failed) return t.button({ type: "button", className: "btn secondary", onclick: load }, t.span({ className: "txt" }, "Try again"));
                return t.table({},
                    t.thead({}, t.tr({},
                        t.th({}, "Name"), t.th({}, "Acts as"), t.th({}, "Can do"), t.th({}, "Last used"), t.th({}, "Expires"), t.th({ className: "min-width" }))),
                    t.tbody({},
                        ...data.items.map((tok) => t.tr(
                            {
                                rid: tok.id, tabIndex: 0, role: "button", className: "handle", ariaLabel: `Open the token ${nameOf(tok)}`,
                                onclick: () => open(tok),
                                onkeypress: (e) => {
                                    if (e.key === "Enter" || e.key === " ") {
                                        e.preventDefault();
                                        open(tok);
                                    }
                                },
                            },
                            t.td({}, nameOf(tok), t.div({ className: "txt-hint txt-sm" }, tok.prefix + "…", tok.clientId ? " · oauth: " + tok.clientId : "")),
                            t.td({}, ownerOf(tok), t.div({ className: "txt-hint txt-sm" }, tok.ownerCollection)),
                            t.td({}, tok.scopes.length ? some(tok) : "Everything its owner can do"),
                            t.td({}, when(tok.lastUsed, "Never")),
                            t.td({}, when(tok.expires, "Never")),
                            t.td({ className: "min-width txt-hint" }, t.i({ className: "ri-arrow-right-line", ariaHidden: true })))),
                        data.items.length ? null : t.tr({}, t.td({ colSpan: 6, className: "txt-center txt-hint" }, "No API tokens yet."))));
            });
    }

    ((window.pocketone ||= {}).settingsPages ||= {})["api-tokens"] = { title: "API tokens", draw };
})();

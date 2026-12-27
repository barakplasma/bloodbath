// Settings → Extensions → Access: the app's policy (PocketOne ext/access), a table of who can use what. The rows are kept
// by settings/v1's access section: a switch for each row an extension or pocketone.yaml brings ("row:<id>"), and the
// app's own rows as text, one per line. Each change sends only what it changes, and the text the rows were edited from,
// so it's refused when someone else changed them. Served at /_/extensions/access/main.js.
(() => {
    const API = "/api/_c/settings/v1";
    const ALL = "@all"; // ends a grant that reaches everyone's data
    const EVERY = "*"; // of who: every auth collection

    const send = (path, body) =>
        app.pb.send(API + path, body ? { method: "POST", body, requestKey: null } : { requestKey: null });

    // One row as text, `who [where filter] => grant, grant`, and back: as MarshalRow and ParseRow (access.go) do.
    function parse(line) {
        const i = line.lastIndexOf("=>");
        const head = line.slice(0, i).trim();
        const at = head.indexOf(" where ");
        return {
            who: (at < 0 ? head : head.slice(0, at)).trim(),
            where: at < 0 ? "" : head.slice(at + 7).trim(),
            grants: line.slice(i + 2).split(",").map((g) => g.trim()).filter(Boolean),
        };
    }
    const format = ({ who, where, grants }) => `${who}${where ? " where " + where : ""} => ${grants.join(", ")}`;
    const linesOf = (text) => text.split("\n").filter((l) => l.trim());

    // What a permission can be for, in words
    // ---------------------------------------------------------------

    // contractScopes are the scopes of the app's features, named as the API tokens page names them; none without that extension
    async function contractScopes() {
        let found;
        try {
            found = (await app.pb.send("/api/_c/api-tokens/v1/scopes", { requestKey: null })).scopes;
        } catch (err) {
            if (err.status === 404) return [];
            throw err;
        }
        const about = Object.fromEntries(found.map((s) => [s.name, s.description]));
        return found
            .filter((s) => !s.collections?.length || s.collections.some((c) => c !== "_superusers")) // the others are superusers' alone
            .filter((s) => !(s.name.endsWith(":read") && about[s.name.slice(0, -5)] === s.description)) // the same as the whole one
            .map((s) => ({ name: s.name, title: (s.title || s.name) + (s.name.endsWith(":read") ? " (read only)" : ""), description: s.description }))
            .sort((a, b) => a.title.localeCompare(b.title));
    }

    // named is a grant in words, whether it reaches everyone's data, and what it allows
    function named(scopes, grant) {
        const wide = grant.endsWith(ALL);
        const name = wide ? grant.slice(0, -ALL.length) : grant;
        const known = scopes.find((s) => s.name === name);
        const title = name === "*" ? "Everything" : known?.title || name;
        return { name, wide, title, description: known?.description || "" };
    }

    const superusersAside = (c) => c.type === "auth" && c.name !== "_superusers";
    const whoText = (who) => (who === EVERY ? "Every signed-in account" : ["Accounts in ", t.strong({}, who)]);

    // The server's words for a row it refuses start with the row's place in the list, which the screen doesn't show.
    function fail(err) {
        const said = err?.response?.message?.replace(/^row settings\.\d+: /, "");
        if (err?.status === 400 && said) app.toasts.error(said[0].toUpperCase() + said.slice(1));
        else app.checkApiError(err);
    }

    const askToDiscard = () => new Promise((done) =>
        app.modals.confirm("You have unsaved changes. Do you really want to close the panel?", () => done(true), () => done(false)));

    function show(modal) {
        document.body.appendChild(modal);
        app.modals.open(modal);
    }

    // One permission
    // ---------------------------------------------------------------

    // openRow edits the app's own row at index, or adds one after the last. text is what the rows were when the page
    // read them; save(text, was) stores them and reports whether it did.
    function openRow({ text, index, scopes, save }) {
        const id = "access_" + app.utils.randomString();
        const lines = linesOf(text);
        const isNew = index === undefined;
        const row = isNew ? null : parse(lines[index]);
        const collections = app.store.collections.filter(superusersAside).map((c) => c.name).sort();
        const data = store({
            who: row?.who || collections[0] || EVERY,
            where: row?.where || "",
            grants: [], // { name, wide }
            typed: "",
            saving: false,
        });
        const has = (name) => data.grants.some((g) => g.name === name);

        function add(name, wide = false) {
            if (!has(name)) data.grants.push({ name, wide });
            else if (wide) data.grants.find((g) => g.name === name).wide = true;
        }
        for (const g of row?.grants || []) add(named([], g).name, named([], g).wide);

        const written = () => format({ who: data.who, where: data.where.replace(/\s*\n\s*/g, " ").trim(), grants: data.grants.map((g) => g.name + (g.wide ? ALL : "")) });
        const before = written();
        let closing = false;

        const whoOptions = [...new Set([...collections, data.who, EVERY])].map((c) => ({ value: c, label: () => t.span({}, whoText(c)) }));
        // addTyped adds the scopes typed by hand, or says which isn't one
        function addTyped() {
            const typed = data.typed.split(/[\s,]+/).filter(Boolean);
            const bad = typed.find((g) => !/^(\*|[a-z0-9_:]+)(@all)?$/.test(g));
            if (bad) {
                app.toasts.error(`"${bad}" isn't a scope. A scope has lower-case letters, digits, ":" and "_", and can end in @all.`);
                return false;
            }
            for (const g of typed) add(named([], g).name, named([], g).wide);
            data.typed = "";
            return true;
        }

        async function submit() {
            if (data.saving || !addTyped()) return;
            if (!data.grants.length) {
                app.toasts.error("Choose what they can use.");
                return;
            }
            const line = written();
            if (format(parse(line)) !== line) {
                app.toasts.error("This filter can't be saved as it is.");
                return;
            }
            data.saving = true;
            const next = isNew ? [...lines, line] : lines.with(index, line);
            const saved = await save(next.join("\n"), text);
            data.saving = false;
            if (!saved) return;
            app.toasts.success(isNew ? "Added the permission." : "Saved the permission.");
            closing = true;
            app.modals.close(modal);
        }

        function remove() {
            app.modals.confirm("Remove this permission? These accounts lose what it lets them use, unless another one gives it.", async () => {
                if (!(await save(lines.toSpliced(index, 1).join("\n"), text))) return;
                app.toasts.success("Removed the permission.");
                closing = true;
                app.modals.close(modal);
            }, null, { yesButton: "Remove", noButton: "Cancel" });
        }

        // the scopes to choose from, by name, without the ones chosen
        const choices = () => scopes.filter((s) => !has(s.name)).map((s) => ({
            value: s.name,
            label: () => t.div({ className: "content" },
                t.div({}, s.title, s.title === s.name ? null : t.span({ className: "txt-hint txt-sm" }, " ", s.name)),
                t.div({ className: "txt-hint txt-sm" }, s.description)),
        }));

        const chosen = (g) => {
            const words = named(scopes, g.name);
            const wideId = `${id}_wide_${g.name}`;
            return t.div({ rid: g.name, className: "list-item" },
                t.div({ className: "content block" },
                    t.strong({}, words.title),
                    words.title === g.name ? null : t.span({ className: "txt-hint txt-sm" }, " ", g.name),
                    t.div({ className: "txt-hint txt-sm" }, words.description)),
                t.div({ className: "field", style: "width:auto;flex-shrink:0" },
                    t.input({ id: wideId, type: "checkbox", className: "switch", checked: () => g.wide, onchange: (e) => (g.wide = e.target.checked) }),
                    t.label({ htmlFor: wideId }, t.span({ className: "txt" }, "Everyone's data"))),
                t.nav({ className: "actions" },
                    t.button({ type: "button", className: "btn sm circle secondary transparent", ariaLabel: app.attrs.tooltip(`Remove ${words.title}`),
                        onclick: () => (data.grants = data.grants.filter((x) => x.name !== g.name)) },
                        t.i({ className: "ri-close-line", ariaHidden: true }))));
        };

        const modal = t.div(
            {
                pbEvent: "accessPermissionModal",
                className: "modal",
                onbeforeclose: (_, forced) => {
                    if (data.saving) return false;
                    if (forced || closing || (written() === before && !data.typed)) return true;
                    return askToDiscard();
                },
                onafterclose: (el) => el?.remove(),
            },
            t.header({ className: "modal-header" },
                t.h6({}, isNew ? "New permission" : "Edit permission"),
                isNew ? null : t.button({ type: "button", title: "More options", className: "btn sm circle transparent m-l-auto", "html-popovertarget": id + "_more" },
                    t.i({ className: "ri-more-line", ariaHidden: true })),
                isNew ? null : t.div({ id: id + "_more", className: "dropdown sm nowrap", popover: "auto" }, (el) =>
                    t.button({ type: "button", className: "dropdown-item txt-danger", onclick: () => { el.hidePopover(); remove(); } },
                        t.i({ className: "ri-delete-bin-7-line", ariaHidden: true }), t.span({ className: "txt" }, "Remove")))),
            t.form({ id, className: "modal-content", autocomplete: "off", inert: () => data.saving, onsubmit: (e) => { e.preventDefault(); submit(); } },
                t.div({ className: "grid" },
                    t.div({ className: "col-lg-12" },
                        t.div({ className: "field required" },
                            t.label({ htmlFor: id + "_who" }, "Who"),
                            app.components.select({ id: id + "_who", required: true, options: whoOptions, value: () => data.who,
                                onchange: (sel) => { if (sel?.[0]) data.who = sel[0].value; } }))),
                    // it stays while it has a filter, so choosing every account never drops one unseen
                    t.div({ className: "col-lg-12", hidden: () => data.who === EVERY && !data.where },
                        t.div({ className: "field" },
                            t.label({ htmlFor: id + "_where" }, "Only those that match"),
                            app.components.codeEditor({ id: id + "_where", language: "pbrule", singleLine: true, placeholder: "Every account in the collection, or a filter such as role = 'editor'",
                                value: () => data.where, oninput: (v) => (data.where = v),
                                autocomplete: (word) => app.utils.collectionAutocompleteKeys(app.store.collections.find((c) => c.name === data.who), word, { requestKeys: false, collectionJoinKeys: false }) })),
                        t.div({ className: "field-help" }, () => data.who === EVERY
                            ? "A filter needs one collection. Choose it above, or empty the filter."
                            : "A filter on the account's own record, written like an API rule.")),
                    t.div({ className: "col-lg-12" },
                        t.div({ className: "field" },
                            t.label({ htmlFor: id + "_scope" }, "Can use"),
                            app.components.select({ id: id + "_scope", placeholder: "Add something they can use", options: choices, value: "",
                                onchange: (sel) => { if (sel?.[0]) add(sel[0].value); } })),
                        t.div({ className: "list m-t-10", hidden: () => !data.grants.length }, () => data.grants.map(chosen)),
                        t.div({ className: "field-help", hidden: () => !data.grants.length },
                            "Where data belongs to an account, as in Billing, a permission is for the account's own unless Everyone's data is on. What the whole app shares is reached in full either way.")),
                    t.div({ className: "col-lg-12" },
                        t.div({ className: "fields" },
                            t.div({ className: "field" },
                                t.label({ htmlFor: id + "_typed" }, "Another scope"),
                                t.input({ id: id + "_typed", type: "text", className: "txt-code", placeholder: "billing:refunds", value: () => data.typed, oninput: (e) => (data.typed = e.target.value),
                                    onkeydown: (e) => { if (e.key === "Enter") { e.preventDefault(); addTyped(); } } })),
                            t.div({ className: "field addon" },
                                t.button({ type: "button", className: "btn sm secondary", disabled: () => !data.typed.trim(), onclick: addTyped }, "Add"))),
                        t.div({ className: "field-help" }, "For one that isn't in the list. * is everything.")))),
            t.footer({ className: "modal-footer" },
                t.button({ type: "button", className: "btn transparent m-r-auto", disabled: () => data.saving, onclick: () => app.modals.close(modal) },
                    t.span({ className: "txt" }, "Cancel")),
                t.button({ "html-form": id, type: "submit", className: () => `btn expanded ${data.saving ? "loading" : ""}`, disabled: () => data.saving || (!isNew && written() === before && !data.typed) },
                    t.span({ className: "txt" }, isNew ? "Add permission" : "Save changes"))));
        show(modal);
    }

    // The app's own rows as text
    // ---------------------------------------------------------------

    function openText({ text, field, save }) {
        const id = "access_text_" + app.utils.randomString();
        const data = store({ text, saving: false });
        let closing = false;

        async function submit() {
            data.saving = true;
            const saved = await save(data.text, text);
            data.saving = false;
            if (!saved) return;
            app.toasts.success("Saved the permissions.");
            closing = true;
            app.modals.close(modal);
        }

        const modal = t.div(
            {
                pbEvent: "accessTextModal",
                className: "modal popup lg",
                onbeforeclose: (_, forced) => {
                    if (data.saving) return false;
                    return forced || closing || data.text === text ? true : askToDiscard();
                },
                onafterclose: (el) => el?.remove(),
            },
            t.header({ className: "modal-header" }, t.h6({}, "Your permissions as text")),
            t.form({ id, className: "modal-content", inert: () => data.saving, onsubmit: (e) => { e.preventDefault(); submit(); } },
                t.div({ className: "field" },
                    t.label({ htmlFor: id + "_rows" }, "Permissions"),
                    t.textarea({ id: id + "_rows", className: "txt-code", rows: Math.min(20, Math.max(6, linesOf(text).length + 2)), spellcheck: false,
                        placeholder: field?.placeholder || "", value: () => data.text, oninput: (e) => (data.text = e.target.value) })),
                t.div({ className: "field-help" }, field?.help || "")),
            t.footer({ className: "modal-footer" },
                t.button({ type: "button", className: "btn transparent m-r-auto", disabled: () => data.saving, onclick: () => app.modals.close(modal) },
                    t.span({ className: "txt" }, "Cancel")),
                t.button({ "html-form": id, type: "submit", className: () => `btn expanded ${data.saving ? "loading" : ""}`, disabled: () => data.saving || data.text === text },
                    t.span({ className: "txt" }, "Save changes"))));
        show(modal);
    }

    // The page
    // ---------------------------------------------------------------

    function draw() {
        const data = store({ loading: true, failed: false, saving: false, given: [], values: {}, text: "", field: null, scopes: [] });

        function apply(values) {
            data.text = values.rows;
            data.values = values;
        }

        async function load() {
            try {
                const [list, got, scopes] = await Promise.all([send(""), send("/get?extension=access"), contractScopes()]);
                const fields = list.sections.find((s) => s.extension === "access").fields;
                data.scopes = scopes;
                data.field = fields.find((f) => f.key === "rows");
                data.given = fields.filter((f) => f.key.startsWith("row:")).map((f) => ({ key: f.key, about: f.help, ...parse(f.label) }));
                apply(got.values);
                data.failed = false;
            } catch (err) {
                data.failed = true;
                app.checkApiError(err);
            }
            data.loading = false;
        }

        // change saves some of the policy's values and leaves the others as they are
        async function change(values) {
            try {
                apply((await send("/save", { extension: "access", values })).values);
                return true;
            } catch (err) {
                fail(err);
                if (err?.status === 409) load(); // the page shows what's there now; the panel keeps what was typed
                return false;
            }
        }
        const save = (rows, rowsWas) => change({ rows, rowsWas });

        async function toggle(e, row) {
            const on = e.target.checked;
            data.saving = true;
            if (await change({ [row.key]: on })) app.toasts.success(on ? "Turned on." : "Turned off.");
            else e.target.checked = !on;
            data.saving = false;
        }

        const edit = (index) => openRow({ text: data.text, index, scopes: data.scopes, save });

        const whoCell = (r) => t.td({}, whoText(r.who), r.where ? t.div({ className: "txt-hint txt-sm" }, "if ", t.span({ className: "txt-code" }, r.where)) : null);
        const canCell = (r, about) => t.td({},
            t.div({ className: "flex flex-wrap gap-5" }, ...r.grants.map((grant) => {
                const g = named(data.scopes, grant);
                return t.span({ className: `label ${g.name === "*" ? "danger" : ""}`, title: [grant, g.description].filter(Boolean).join(": ") },
                    g.title, g.wide ? t.span({ className: "label sm warning" }, "everyone's data") : null);
            })),
            about ? t.div({ className: "txt-hint txt-sm m-t-5" }, about) : null);

        const givenRow = (r) => {
            const id = "access_" + r.key;
            return t.tr({},
                whoCell(r),
                canCell(r, r.about),
                t.td({ className: "min-width" },
                    t.div({ className: "field" },
                        t.input({ id, type: "checkbox", className: "switch", ariaLabel: `${format(r)}: on`, checked: () => data.values[r.key], disabled: () => data.saving, onchange: (e) => toggle(e, r) }),
                        t.label({ htmlFor: id }))));
        };
        const ownRow = (line, i) => {
            const r = parse(line);
            return t.tr(
                {
                    tabIndex: 0, role: "button", className: "handle", ariaLabel: `Edit ${line}`,
                    onclick: () => edit(i),
                    onkeypress: (e) => {
                        if (e.key === "Enter" || e.key === " ") {
                            e.preventDefault();
                            edit(i);
                        }
                    },
                },
                whoCell(r), canCell(r), t.td({ className: "min-width txt-right txt-hint" }, t.i({ className: "ri-arrow-right-line", ariaHidden: true })));
        };

        load();
        return t.div({ pbEvent: "accessPage" },
            t.div({ className: "flex m-b-sm" },
                t.p({ className: "txt-hint m-0", style: "flex:1" },
                    "What accounts can use. An account has every permission whose row it matches. Superusers can always do everything."),
                t.button({ type: "button", className: "btn sm secondary", disabled: () => data.loading || data.failed, onclick: () => openText({ text: data.text, field: data.field, save }) },
                    t.span({ className: "txt" }, "Edit as text")),
                t.button({ type: "button", className: "btn sm", disabled: () => data.loading || data.failed, onclick: () => edit() },
                    t.i({ className: "ri-add-line", ariaHidden: true }), t.span({ className: "txt" }, "New permission"))),
            () => {
                if (data.loading) return t.div({ className: "block txt-center" }, t.span({ className: "loader" }));
                if (data.failed) return t.button({ type: "button", className: "btn secondary", onclick: load }, t.span({ className: "txt" }, "Try again"));
                const own = linesOf(data.text);
                return t.table({},
                    t.thead({}, t.tr({}, t.th({}, "Who"), t.th({}, "Can use"), t.th({ className: "min-width" }, "On"))),
                    t.tbody({},
                        ...data.given.map(givenRow),
                        ...own.map(ownRow),
                        data.given.length || own.length ? null : t.tr({}, t.td({ colSpan: 3, className: "txt-center txt-hint" }, "Only superusers have permissions."))));
            },
            t.p({ className: "txt-hint txt-sm m-t-sm" },
                "A row with a switch comes from an extension or pocketone.yaml, so it can only be turned on or off here. API tokens and MCP connections can do less than their account, never more."));
    }

    ((window.pocketone ||= {}).settingsPages ||= {}).access = { title: "Access", draw };
})();

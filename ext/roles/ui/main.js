// Settings → Extensions → Roles: who may do what in the app (PocketOne ext/roles). One tab has the roles and what each
// may do, the other the people who have them. Both read and change records with PocketBase's own API, as a superuser.
// Served at /_/extensions/roles/main.js.
(() => {
    const ROLES = "_roles_roles";
    const quiet = { requestKey: null };
    const nameOf = (r) => r.label || r.name;
    const byLabel = (a, b) => nameOf(a).localeCompare(nameOf(b));
    const called = (who) => who.email || who.name || who.username || who.id;
    const people = (n) => `${n} ${n === 1 ? "person" : "people"}`;
    const slug = (label) => label.normalize("NFKD").replace(/[\u0300-\u036f]/g, "").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "");

    // the collections whose accounts can have roles: the ones with the field that points at the roles
    const accounts = () => app.store.collections.filter((c) => c.type === "auth" && c.name !== "_superusers");
    const isOn = (c) => c.fields.some((f) => f.name === "roles" && f.type === "relation" && f.collectionId === "pbc_roles_roles");

    const askToDiscard = () => new Promise((done) =>
        app.modals.confirm("You have unsaved changes. Do you really want to close the panel?", () => done(true), () => done(false)));

    // panel opens a form in a panel at the side. body draws its fields, save(data) stores it and throws what was refused,
    // and changed() reports whether closing loses something.
    function panel({ title, name, body, button, data, save, done, remove }) {
        const id = "roles_" + app.utils.randomString();
        const before = JSON.stringify(data);
        const state = store({ saving: false });
        const changed = () => JSON.stringify(data) !== before;
        let closing = false;
        const close = () => {
            closing = true;
            app.modals.close(modal);
        };
        async function submit() {
            if (state.saving) return;
            state.saving = true;
            try {
                const said = await save(data);
                if (said === false) return;
                app.toasts.success(said);
                app.store.errors = null;
                close();
                done();
            } catch (err) {
                app.checkApiError(err);
            } finally {
                state.saving = false;
            }
        }
        const modal = t.div(
            {
                pbEvent: name,
                className: "modal",
                onbeforeclose: (_, forced) => {
                    if (state.saving && !closing) return false;
                    return forced || closing || !changed() ? true : askToDiscard();
                },
                onafterclose: (el) => {
                    app.store.errors = null;
                    el?.remove();
                },
            },
            t.header({ className: "modal-header" },
                t.h6({}, title),
                remove ? t.button({ type: "button", title: "More options", className: "btn sm circle transparent m-l-auto", "html-popovertarget": id + "_more" },
                    t.i({ className: "ri-more-line", ariaHidden: true })) : null,
                remove ? t.div({ id: id + "_more", className: "dropdown sm nowrap", popover: "auto" }, (el) =>
                    t.button({ type: "button", className: "dropdown-item txt-danger", onclick: () => { el.hidePopover(); remove(close); } },
                        t.i({ className: "ri-delete-bin-7-line", ariaHidden: true }), t.span({ className: "txt" }, "Delete"))) : null),
            t.form({ id, className: "modal-content", autocomplete: "off", inert: () => state.saving, onsubmit: (e) => { e.preventDefault(); submit(); } },
                t.div({ className: "grid" }, ...body(id).map((part) => part && t.div({ className: "col-12" }, part)))),
            t.footer({ className: "modal-footer" },
                t.button({ type: "button", className: "btn transparent m-r-auto", disabled: () => state.saving, onclick: () => app.modals.close(modal) },
                    t.span({ className: "txt" }, "Cancel")),
                t.button({ "html-form": id, type: "submit", className: () => `btn expanded ${state.saving ? "loading" : ""}`, disabled: () => state.saving },
                    t.span({ className: "txt" }, button))));
        document.body.appendChild(modal);
        app.modals.open(modal);
    }

    const text = (id, data, name, label, props = {}, help = "") => [
        t.div({ className: `field ${props.required ? "required" : ""}` },
            t.label({ htmlFor: `${id}_${name}` }, label),
            t.input({ id: `${id}_${name}`, name, type: "text", value: () => data[name], oninput: (e) => (data[name] = e.target.value), ...props })),
        help ? t.div({ className: "field-help" }, help) : null,
    ];

    // boxes are things to tick, whose values are kept in data[name]
    const boxes = (id, data, name, options) => options.map((o) => {
        const box = `${id}_${o.value}`;
        return t.div({ className: "field m-b-10" },
            t.input({
                id: box, type: "checkbox", checked: () => data[name].includes(o.value),
                onchange: (e) => (data[name] = e.target.checked ? [...data[name], o.value] : data[name].filter((v) => v !== o.value)),
            }),
            t.label({ htmlFor: box }, t.span({ className: "txt" }, o.label, " ", o.note || null,
                o.help ? t.div({ className: "txt-hint txt-sm" }, o.help) : null)));
    });
    const hint = (words) => t.p({ className: "txt-hint m-0" }, words);

    // scopesFor are the scopes a role can have, and those of has that nothing declares: the role keeps them until someone
    // unticks them.
    const scopesFor = (known, has) => [
        ...known,
        ...has.filter((name) => !known.some((s) => s.name === name)).map((name) => ({ name, label: name, gone: true })),
    ];

    // One role
    // ---------------------------------------------------------------

    function openRole({ role, scopes, held, done }) {
        const has = role?.scopes || [];
        const shown = scopesFor(scopes, has);
        const data = store({ label: role?.label || "", description: role?.description || "", name: "", scopes: [...has] });
        panel({
            name: "rolesRoleModal", data, done, title: role ? "Edit role" : "New role", button: role ? "Save changes" : "Add role",
            body: (id) => [
                role ? hint(["Code calls this role ", t.code({}, role.name), ". Changes apply at once to everyone who has it."]) : null,
                text(id, data, "label", "Name", { required: true, placeholder: "Editor" }),
                text(id, data, "description", "Description", { placeholder: "Who it is for" }),
                ...[...new Set(shown.map((p) => p.group || ""))].map((group) => t.div({},
                    t.h6({ className: "m-b-10" }, group || "This app"),
                    ...boxes(id, data, "scopes", shown.filter((p) => (p.group || "") === group).map((p) => ({
                        value: p.name, label: nameOf(p), help: p.description,
                        note: [t.span({ className: "txt-hint txt-sm txt-code" }, p.name), p.gone ? t.span({ className: "label sm warning m-l-5" }, "Not in use") : null],
                    }))))),
                shown.length ? null : hint("There are no scopes to choose from yet. The app's hooks, its pages and its extensions declare them."),
                role ? null : text(id, data, "name", "Code name", { className: "txt-code", placeholder: "Made from the name", spellcheck: false },
                    "What the app's code calls this role. It can't be changed later."),
            ],
            async save() {
                const values = { label: data.label.trim(), description: data.description.trim(), scopes: data.scopes };
                if (role) await app.pb.collection(ROLES).update(role.id, values, quiet);
                else await app.pb.collection(ROLES).create({ ...values, name: data.name.trim() || slug(values.label) }, quiet);
                return role ? "Saved the role." : "Added the role.";
            },
            remove: role && ((close) => app.modals.confirm(
                `Delete the role ${nameOf(role)}? ` + (held ? `${people(held)} will lose it, and what it lets them do.` : "Nobody has it."),
                async () => {
                    try {
                        await app.pb.collection(ROLES).delete(role.id, quiet);
                    } catch (err) {
                        return app.checkApiError(err);
                    }
                    app.toasts.success("Deleted the role.");
                    close();
                    done();
                }, null, { yesButton: "Delete", noButton: "Cancel" })),
        });
    }

    // One person
    // ---------------------------------------------------------------

    function openPerson({ collection, who, roles, done }) {
        const data = store({ roles: [...who.roles] });
        panel({
            name: "rolesPersonModal", data, done, title: called(who), button: "Save changes",
            body: (id) => [
                hint(`An account in ${collection.name}. Changes apply at once.`),
                t.div({}, ...boxes(id, data, "roles", roles.map((r) => ({ value: r.id, label: nameOf(r), help: r.description })))),
                roles.length ? null : hint("There are no roles to give yet. Add one first."),
            ],
            async save() {
                await app.pb.collection(collection.name).update(who.id, { roles: data.roles }, quiet);
                return "Saved the roles.";
            },
        });
    }

    // The collections whose accounts can have roles
    // ---------------------------------------------------------------

    function openCollections(done) {
        const data = store({ on: accounts().filter(isOn).map((c) => c.id) });
        const had = [...data.on];
        panel({
            name: "rolesCollectionsModal", data, done, title: "Collections with roles", button: "Save changes",
            body: (id) => [
                hint("Turning roles on adds a hidden field called roles to the collection. Nobody gets a role until you give them one."),
                t.div({}, ...accounts().map((c) => {
                    const taken = !isOn(c) && c.fields.some((f) => f.name === "roles");
                    const box = `${id}_${c.id}`;
                    return t.div({ className: "field m-b-10" },
                        t.input({ id: box, type: "checkbox", checked: () => data.on.includes(c.id), disabled: had.includes(c.id) || taken,
                            onchange: (e) => (data.on = e.target.checked ? [...data.on, c.id] : data.on.filter((x) => x !== c.id)) }),
                        t.label({ htmlFor: box }, t.span({ className: "txt" }, c.name, taken ? t.span({ className: "txt-hint txt-sm" }, " has another field called roles") : null)));
                })),
                accounts().length ? null : hint("This app has no collection of accounts. Add an auth collection first, such as staff."),
                had.length ? hint("To turn roles off for a collection, remove its roles field.") : null,
            ],
            async save() {
                for (const id of data.on.filter((x) => !had.includes(x))) {
                    await app.pb.send("/api/_ext/roles/collections", { method: "POST", body: { collection: id }, ...quiet });
                }
                await app.store.loadCollections();
                return "Saved the collections.";
            },
        });
    }

    // The page
    // ---------------------------------------------------------------

    const rowProps = (label, open) => ({
        tabIndex: 0, role: "button", className: "handle", ariaLabel: label, onclick: open,
        onkeypress: (e) => {
            if (e.key === "Enter" || e.key === " ") {
                e.preventDefault();
                open();
            }
        },
    });
    const arrow = () => t.td({ className: "min-width txt-right txt-hint" }, t.i({ className: "ri-arrow-right-line", ariaHidden: true }));
    const empty = (n, words) => t.tr({}, t.td({ colSpan: n, className: "txt-center txt-hint" }, words));

    function draw() {
        const data = store({ tab: "roles", loading: true, failed: false, roles: [], scopes: [], held: {}, signIn: null, collection: "", q: "", role: "", page: 1, found: null });
        const on = () => accounts().filter(isOn);
        const current = () => on().find((c) => c.name === data.collection) || on()[0];

        async function load() {
            try {
                // first, since it has the app's Superdash pages declare their scopes. Superdash can be off
                const access = await window.pocketone.access?.().catch((err) => {
                    if (err.status !== 404) throw err;
                });
                const [roles, scopes] = await Promise.all([
                    app.pb.collection(ROLES).getFullList(quiet),
                    app.pb.send("/api/_ext/roles/scopes", quiet),
                ]);
                const held = {};
                await Promise.all(roles.flatMap((r) => on().map(async (c) => {
                    const { totalItems } = await app.pb.collection(c.name).getList(1, 1, { filter: app.pb.filter("roles.id ?= {:id}", { id: r.id }), fields: "id", ...quiet });
                    held[r.id] = (held[r.id] || 0) + totalItems;
                })));
                Object.assign(data, { roles: roles.sort(byLabel), scopes, held, signIn: access?.signIn, failed: false });
                await find();
            } catch (err) {
                data.failed = true;
                app.checkApiError(err);
            }
            data.loading = false;
        }

        let last = 0;
        async function find(page = 1) {
            const c = current(), now = ++last;
            if (!c) return (data.found = null);
            const byName = c.fields.some((f) => f.name === "name" && f.type === "text");
            const filter = [
                data.q.trim() && app.pb.filter(byName ? "(email ~ {:q} || name ~ {:q})" : "email ~ {:q}", { q: data.q.trim() }),
                data.role && app.pb.filter("roles.id ?= {:role}", { role: data.role }),
            ].filter(Boolean).join(" && ");
            const found = await app.pb.collection(c.name).getList(page, 50, { sort: "email", filter, ...quiet });
            if (now === last) data.found = found;
        }
        const search = (page) => find(page).catch((err) => app.checkApiError(err));

        const tabs = () => t.nav({ className: "tabs-header m-b-base" }, ...[["roles", "Roles"], ["people", "People"]].map(([key, label]) =>
            t.button({ type: "button", className: () => `tab-item ${data.tab === key ? "active" : ""}`, onclick: () => (data.tab = key) }, t.span({ className: "txt" }, label))));

        const rolesTab = () => {
            const open = (role) => openRole({ role, scopes: data.scopes, held: data.held[role?.id], done: load });
            return [
                t.div({ className: "flex m-b-sm" },
                    t.p({ className: "txt-hint m-0", style: "flex:1" }, "A role is a set of scopes, which say what someone may do. Superusers can do everything without a role."),
                    t.button({ type: "button", className: "btn sm", onclick: () => open() }, t.i({ className: "ri-add-line", ariaHidden: true }), t.span({ className: "txt" }, "New role"))),
                t.table({},
                    t.thead({}, t.tr({}, t.th({}, "Role"), t.th({}, "May do"), t.th({ className: "min-width" }, "People"), t.th({ className: "min-width" }))),
                    t.tbody({},
                        ...data.roles.map((r) => {
                            const may = scopesFor(data.scopes, r.scopes || []).filter((p) => r.scopes?.includes(p.name));
                            return t.tr(rowProps(`Edit ${nameOf(r)}`, () => open(r)),
                                t.td({}, t.strong({}, nameOf(r)), r.description ? t.div({ className: "txt-hint txt-sm" }, r.description) : null),
                                t.td({}, may.length
                                    ? t.div({ className: "flex flex-wrap gap-5" }, ...may.map((p) => t.span({ className: `label ${p.gone ? "warning" : ""}`, title: p.gone ? p.name + ": not in use" : p.name }, nameOf(p))))
                                    : t.span({ className: "txt-hint" }, "Nothing yet")),
                                t.td({ className: "min-width" }, String(data.held[r.id] || 0)),
                                arrow());
                        }),
                        data.roles.length ? null : empty(4, "No roles yet."))),
            ];
        };

        const peopleTab = () => {
            const c = current();
            const choose = t.button({ type: "button", className: "btn sm secondary", onclick: () => openCollections(load) }, t.span({ className: "txt" }, c ? "Collections with roles" : "Choose a collection"));
            if (!c) return [t.p({ className: "txt-hint" }, "No collection has roles yet. Choose the one whose accounts should have them."), choose];
            const options = (list) => list.map(([value, label]) => ({ value, label }));
            return [
                data.signIn && !data.signIn.includes(c.name) ? t.div({ className: "alert warning m-b-base" }, t.div({ className: "content" },
                    `People in ${c.name} can't sign in to the dashboard, whatever their role. Their roles work in the app itself either way. `,
                    t.a({ href: "#/settings/extensions/superdash" }, "Choose who can sign in"))) : null,
                t.div({ className: "flex gap-10 m-b-sm" },
                    on().length > 1 ? t.div({ className: "field", style: "width:180px" }, app.components.select({
                        ariaLabel: "Collection", required: true, options: options(on().map((x) => [x.name, x.name])), value: () => current()?.name,
                        onchange: (sel) => { if (sel?.[0] && sel[0].value !== current().name) { data.collection = sel[0].value; search(); } },
                    })) : null,
                    t.div({ className: "field", style: "flex:1" }, t.input({ type: "search", ariaLabel: "Search people", placeholder: "Search emails and names", value: () => data.q,
                        oninput: (e) => { data.q = e.target.value; search(); } })),
                    t.div({ className: "field", style: "width:180px" }, app.components.select({
                        ariaLabel: "Role", required: true, options: options([["", "Every role"], ...data.roles.map((r) => [r.id, nameOf(r)])]), value: () => data.role,
                        onchange: (sel) => { if (sel?.[0] && sel[0].value !== data.role) { data.role = sel[0].value; search(); } },
                    })),
                    choose),
                () => t.table({},
                    t.thead({}, t.tr({}, t.th({}, "Person"), t.th({}, "Roles"), t.th({ className: "min-width" }))),
                    t.tbody({},
                        ...(data.found?.items || []).map((who) => {
                            const has = data.roles.filter((r) => who.roles.includes(r.id));
                            return t.tr(rowProps(`Change the roles of ${called(who)}`, () => openPerson({ collection: c, who, roles: data.roles, done: load })),
                                t.td({}, called(who), who.name && who.name !== called(who) ? t.div({ className: "txt-hint txt-sm" }, who.name) : null),
                                t.td({}, has.length ? t.div({ className: "flex flex-wrap gap-5" }, ...has.map((r) => t.span({ className: "label" }, nameOf(r)))) : t.span({ className: "txt-hint" }, "No role")),
                                arrow());
                        }),
                        data.found?.items.length ? null : empty(3, data.q || data.role ? "Nobody matches." : `Nobody has an account in ${c.name}. Add one under Collections.`))),
                () => {
                    const { page = 1, totalPages = 1, totalItems = 0 } = data.found || {};
                    const to = (n, label) => t.button({ type: "button", className: "btn sm secondary", disabled: n < 1 || n > totalPages, onclick: () => search(n) }, t.span({ className: "txt" }, label));
                    return t.div({ className: "flex gap-10 m-t-sm" }, t.span({ className: "txt-hint txt-sm m-r-auto" }, people(totalItems)),
                        ...(totalPages > 1 ? [to(page - 1, "Previous"), to(page + 1, "Next")] : []));
                },
            ];
        };

        load();
        return t.div({ pbEvent: "rolesPage" }, tabs(), () => {
            if (data.loading) return t.div({ className: "block txt-center" }, t.span({ className: "loader" }));
            if (data.failed) return t.button({ type: "button", className: "btn secondary", onclick: load }, t.span({ className: "txt" }, "Try again"));
            return t.div({}, ...(data.tab === "roles" ? rolesTab() : peopleTab()));
        });
    }

    ((window.pocketone ||= {}).settingsPages ||= {}).roles = { title: "Roles", draw };
})();

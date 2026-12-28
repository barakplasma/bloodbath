// Billing's screens in PocketBase's dashboard (PocketOne ext/billing), served at /_/extensions/billing/main.js. A thin
// view: actions call billing/v1, lists read this extension's collections through the records API, and its settings are a
// settings/v1 section, rendered by window.pocketone.settings. Each payment processor has a settings page of its own, linked from here.
(() => {
    const API = "/api/_c/billing/v1/";
    const SCREENS = "/api/_ext/billing/"; // this extension's own routes for its screens
    const ITEMS = "_billing_items";
    const SKUS = "_billing_skus";
    const EVENTS = "_billing_events";
    const PER_PAGE = 100;

    const send = (path, body, query) => app.pb.send(path, body === undefined
        ? { query, requestKey: null }
        : { method: "POST", body, requestKey: null });
    const call = (op, body) => send(API + op, body);
    const get = (op, query) => send(API + op, undefined, query);
    const fail = (err) => app.checkApiError(err);
    const list = (collection, page, perPage, options) => app.pb.collection(collection).getList(page, perPage, { requestKey: null, ...options });
    const count = async (collection, filter) => (await list(collection, 1, 1, { filter, fields: "id" })).totalItems;

    app.store.headerLinks.splice(Math.max(app.store.headerLinks.length - 1, 0), 0, {
        href: "#/billing",
        icon: "ri-bank-card-line",
        label: "Billing",
    });

    // Words and values
    // ---------------------------------------------------------------

    const statusClass = {
        active: "success", trialing: "info", past_due: "danger", unpaid: "danger", paused: "warning", cancelling: "warning",
        ended: "", paid: "success", partially_refunded: "warning", refunded: "", disputed: "danger",
    };
    const kinds = { subscription: "Subscription", order: "One-time purchase", manual: "Granted by hand" };
    const words = (s) => {
        s = (s || "").replaceAll("_", " ");
        return s.charAt(0).toUpperCase() + s.slice(1);
    };
    const hint = (...text) => t.span({ className: "txt-hint" }, ...text);
    const label = (color, ...text) => t.span({ className: `label ${color}`, style: "white-space:nowrap" }, ...text);
    const statusLabel = (s) => label(statusClass[s] || "", words(s));
    // billing/v1 returns RFC 3339 times, the records API "2006-01-02 15:04:05.000Z"; formattedDate takes the latter
    const date = (v, short = true) => (v ? app.components.formattedDate({ value: String(v).replace("T", " "), short }) : hint("N/A"));
    const day = (v) => (v ? new Date(String(v).replace(" ", "T")).toLocaleDateString(undefined, { dateStyle: "medium" }) : "");
    const grantsText = (grants) => Object.entries(grants || {}).map(([k, v]) => `${k} ${v}`).join(", ");
    const noDecimals = /^(bif|clp|djf|gnf|jpy|kmf|krw|mga|pyg|rwf|vnd|vuv|xaf|xof|xpf)$/i;
    const money = (amount, currency) => `${noDecimals.test(currency) ? amount : (amount / 100).toFixed(2)} ${(currency || "").toUpperCase()}`;
    const short = (p) => (p.title || p.name).replace(/ \(.*\)$/, "");
    const titleOf = (procs, name) => (procs.find((p) => p.name === name) ? short(procs.find((p) => p.name === name)) : name);
    const customerHref = (coll, id) => `#/billing/customers/${encodeURIComponent(coll)}/${encodeURIComponent(id)}`;
    const isWhole = (n) => /^\d+$/.test(String(n).trim()) && Number(n) >= 1;
    const anyOf = (field, values) => values.map((v) => app.pb.filter(`${field} = {:v}`, { v })).join(" || ");

    // billing's settings, or null in an app without settings/v1
    const settings = () => send("/api/_c/settings/v1/get?extension=billing").then((r) => r.values, () => null);

    // emailsOf looks up the accounts of items the processor gave no email for (grants): { "<collection>/<id>": email }
    async function emailsOf(items) {
        const byCollection = {};
        for (const it of items) {
            if (!it.email) (byCollection[it.owner_collection] ||= new Set()).add(it.owner);
        }
        const out = {};
        for (const [coll, set] of Object.entries(byCollection)) {
            const ids = [...set];
            for (let i = 0; i < ids.length; i += 30) {
                const found = await list(coll, 1, 30, { filter: anyOf("id", ids.slice(i, i + 30)), fields: "id,email" })
                    .catch(() => ({ items: [] })); // the collection is gone: show the ids
                for (const a of found.items) out[`${coll}/${a.id}`] = a.email;
            }
        }
        return out;
    }

    // Page parts
    // ---------------------------------------------------------------

    function sidebar() {
        const links = [
            ["#/billing", "ri-dashboard-line", "Overview"],
            ["#/billing/customers", "ri-group-line", "Customers"],
            ["#/billing/skus", "ri-price-tag-3-line", "SKUs"],
            ["#/billing/events", "ri-pulse-line", "Events"],
            ["#/billing/settings", "ri-settings-3-line", "Settings"],
        ];
        return app.components.pageSidebar({ className: "billing-sidebar" },
            t.nav({ className: "sidebar-content scrollable" },
                t.details({ className: "nav-group", open: true },
                    t.summary({ tabIndex: -1, onfocusout: () => false, onclick: () => false, onkeyup: () => false }, "Billing"),
                    ...links.map(([href, icon, text]) => t.a({
                        href,
                        className: () => `nav-item ${app.utils.isActivePath(href, href !== "#/billing") ? "active" : ""}`,
                    }, t.i({ className: icon, ariaHidden: true }), t.span({ className: "txt" }, text))))));
    }

    // layout is a Billing page. A wide one is a list: its table goes from edge to edge, and total() is in the footer.
    function layout({ crumbs, refresh, search = null, primary = [], wide = false, total = null }, ...content) {
        return t.div({ className: "page page-billing" },
            sidebar(),
            t.div({ className: "page-content full-height" },
                t.header({ className: "page-header" },
                    t.nav({ className: "breadcrumbs" }, ...crumbs.map((c) => t.div({ className: "breadcrumb-item" }, c))),
                    refresh ? t.div({ className: "page-header-secondary-btns" }, app.components.refreshButton({ onclick: refresh })) : null,
                    search,
                    primary.length ? t.div({ className: "page-header-primary-btns" }, ...primary) : null),
                ...(wide ? content : [t.div({ className: "wrapper m-b-base" }, ...content)]),
                t.footer({ className: "page-footer" },
                    total ? t.span({ className: "txt" }, "Total: ", () => total() ?? "...") : null,
                    app.components.credits())));
    }

    const loader = () => t.div({ className: "block txt-center" }, t.span({ className: "loader" }));
    const button = (text, onclick, className = "", icon = "") => t.button({ type: "button", className: `btn ${className}`, onclick },
        icon ? t.i({ className: icon, ariaHidden: true }) : null, t.span({ className: "txt" }, text));
    const filterSelect = (text, options, value, onchange) => t.div({ className: "field", style: "width:170px" },
        t.select({ ariaLabel: text, onchange: (e) => onchange(e.target.value) },
            ...options.map(([v, l]) => t.option({ value: v, selected: () => value() === v }, l))));

    // stacked is a list item's content, one part under the other
    const stacked = (...parts) => t.div({ className: "content" }, t.div({ className: "block" }, ...parts));

    // row is a table row that opens something
    const row = (open, ...cells) => t.tr({
        tabIndex: 0,
        className: "handle",
        onclick: open,
        onkeydown: (e) => {
            if (e.target === e.currentTarget && (e.key === "Enter" || e.key === " ")) {
                e.preventDefault();
                open();
            }
        },
    }, ...cells, t.td({ className: "min-width col-meta" }, t.i({ className: "ri-arrow-right-line", ariaHidden: true })));
    const cell = (name, ...content) => t.td({ "html-data-name": name }, ...content);

    // table shows data.items: a row for each, or what to say when there are none
    function table(data, columns, draw, empty) {
        return t.table({ className: "responsive-table" },
            t.thead({ className: "sticky" }, t.tr(null, ...columns.map((c) => t.th(null, c)), t.th({ className: "col-meta", ariaHidden: true }))),
            t.tbody(null, () => {
                if (data.items.length) return data.items.map(draw);
                return t.tr(null, t.td({ colSpan: 99, style: "height:59px" },
                    data.loading ? t.span({ className: "skeleton-loader" }) : t.div({ className: "txt-center txt-hint p-sm" }, empty())));
            }));
    }
    const moreButton = (data, load) => () => (data.items.length && data.items.length < data.total
        ? t.div({ className: "block txt-center p-sm" },
            t.button({ type: "button", className: () => `btn secondary expanded ${data.loading ? "loading" : ""}`, disabled: () => data.loading, onclick: () => load(true) },
                t.span({ className: "txt" }, "Load more")))
        : null);

    // details is a two-column table: [name, content] rows, without the empty ones
    const details = (rows) => t.table({ className: "responsive-table" }, t.tbody(null,
        ...rows.filter(([, v]) => v).map(([name, v]) => t.tr(null, t.th({ className: "min-width" }, name), t.td(null, v)))));

    function openModal(modal) {
        document.body.appendChild(modal);
        app.modals.open(modal);
    }

    // formModal is a modal with a form. submit saves it, and leaves the modal open by returning false or throwing.
    function formModal({ title, className = "popup", save, submit, state = store({ busy: false, dirty: false }), menu = null, after = null }, ...fields) {
        const id = "billing_" + app.utils.randomString();
        app.store.errors = null;
        const modal = t.div({
            className: `modal ${className}`,
            onbeforeclose: (_, forced) => {
                if (forced || (!state.dirty && !state.busy)) return;
                if (state.busy) return false;
                return new Promise((r) =>
                    app.modals.confirm("You have unsaved changes. Do you really want to discard them?", () => r(true), () => r(false), { yesButton: "Yes, discard" }));
            },
            onafterclose: (el) => el?.remove(),
        },
            t.header({ className: "modal-header" }, t.h5(null, title), menu),
            t.div({ className: "modal-content" },
                t.form({
                    id,
                    className: "grid",
                    inert: () => state.busy,
                    oninput: () => (state.dirty = true),
                    onchange: () => (state.dirty = true),
                    onsubmit: async (e) => {
                        e.preventDefault();
                        if (state.busy) return;
                        state.busy = true;
                        let done;
                        try {
                            done = (await submit()) !== false;
                        } catch (err) {
                            fail(err);
                        }
                        state.busy = false;
                        if (done) {
                            state.dirty = false;
                            app.modals.close(modal);
                        }
                    },
                }, ...fields),
                after),
            t.footer({ className: "modal-footer" },
                t.button({ type: "button", className: "btn transparent m-r-auto", disabled: () => state.busy, onclick: () => app.modals.close(modal) },
                    t.span({ className: "txt" }, "Cancel")),
                t.button({ "html-form": id, type: "submit", className: () => `btn expanded ${state.busy ? "loading" : ""}`, disabled: () => state.busy },
                    t.span({ className: "txt" }, save))));
        openModal(modal);
        return modal;
    }
    const wideCol = (...content) => t.div({ className: "col-lg-12" }, ...content);
    const halfCol = (...content) => t.div({ className: "col-lg-6" }, ...content);
    function field(text, input, help) {
        input.id = "billing_" + app.utils.randomString();
        return [t.div({ className: "field" }, t.label({ htmlFor: input.id }, text), input), help ? t.div({ className: "field-help" }, help) : null];
    }

    // ask says what will happen, then does it. say is one paragraph or more; a failure is shown and leaves the question open.
    function ask(title, say, yesButton, run) {
        app.modals.confirm(
            t.div({ className: "block txt-center" }, t.h6(null, title), ...[say].flat().filter(Boolean).map((p) => t.p(null, p))),
            async () => {
                try {
                    await run();
                } catch (err) {
                    fail(err);
                    return false;
                }
            },
            null,
            { yesButton, noButton: "Cancel" },
        );
    }

    // Overview
    // ---------------------------------------------------------------

    // setupSteps are what it takes before anyone can buy, done or not
    async function setupSteps({ checkout, processors: all }) {
        const ready = all.filter((p) => p.configured);
        const taking = all.find((p) => p.name === checkout);
        const names = all.map(short);
        const at = taking || ready[0];
        const [skus, prices] = await Promise.all([count(SKUS, ""), at?.skuCollection ? count(at.skuCollection, "") : 1]);
        const steps = [{ done: ready.length > 0, title: "Connect a payment processor" }];
        if (!all.length) {
            steps[0].text = "Add a processor extension (Stripe, Paddle or Creem) to this app's build. Until then you can still grant SKUs by hand.";
        } else if (all.length === 1) {
            Object.assign(steps[0], { text: `${names[0]} takes the payments.`, label: "Connect " + names[0], href: all[0].setupUrl || "#/billing/settings" });
        } else {
            Object.assign(steps[0], {
                text: `It takes the payments. One of ${names.slice(0, -1).join(", ")} and ${names.at(-1)} is enough.`, label: "Connect one", href: "#/billing/settings",
            });
            steps.push({
                done: !!taking?.configured, title: "Choose which one takes checkouts", text: "More than one is installed, so the app needs to know where to send buyers.",
                ...(ready.length ? { label: "Choose", href: "#/billing/settings" } : {}),
            });
        }
        steps.push(skus && !prices
            ? { done: false, title: "Give your SKU a price", text: `Add the price ${short(at)} charges for it.`, label: "Open SKUs", href: "#/billing/skus" }
            : { done: skus > 0, title: "Add something to sell", text: "A SKU says what it gives the buyer and what it costs.", label: "New SKU", href: "#/billing/skus?new=1" });
        return steps;
    }

    // troubles are what needs attention: { title, text, count, href }
    async function troubles(processors) {
        const week = new Date(Date.now() - 7 * 86400000).toISOString().replace("T", " ");
        const recent = new Date(Date.now() - 3 * 86400000).toISOString().replace("T", " ");
        const byStatus = [
            ["past_due", "A payment failed, and the processor is trying again."],
            ["unpaid", "The processor stopped trying, so these give nothing now."],
            ["disputed", "The buyer asked their bank for the money back."],
        ].map(async ([s, text]) => ({ title: words(s), text, count: await count(ITEMS, `status = '${s}'`), href: "#/billing/customers?status=" + s }));
        const errors = list(EVENTS, 1, 1, { sort: "-created", filter: app.pb.filter("error != '' && created >= {:week}", { week }) }).then((r) => ({
            title: "Webhook errors this week", text: r.items[0]?.error, count: r.totalItems, href: "#/billing/events?errors=1",
        }));
        // a processor whose latest webhook failed: what it sells isn't getting here
        const broken = processors.map(async (p) => {
            const [last] = (await list(EVENTS, 1, 1, { sort: "-created", filter: app.pb.filter("processor = {:p} && created >= {:recent}", { p: p.name, recent }) })).items;
            return { title: `Fix ${short(p)}'s webhooks`, text: `The latest one failed: ${last?.error}`, count: last?.error ? 1 : 0, href: "#/billing/events?errors=1&processor=" + p.name };
        });
        return (await Promise.all([...broken, ...byStatus, errors])).filter((x) => x.count);
    }

    app.routes.superuserOnly("#/billing", () => {
        app.store.title = "Billing";
        const data = store({ loading: true, ready: false, items: [], emails: {}, processors: [], counts: [], troubles: [], steps: [] });
        async function load() {
            data.loading = true;
            try {
                const procs = await call("processors");
                const [steps, found, items, counts] = await Promise.all([
                    setupSteps(procs),
                    troubles(procs.processors),
                    list(ITEMS, 1, 8, { sort: "-updated" }),
                    Promise.all([["Active", "active"], ["Trialing", "trialing"], ["Cancelling", "cancelling"], ["Paid orders", "paid"]]
                        .map(async ([title, status]) => ({ title, status, count: await count(ITEMS, `status = '${status}'`) }))),
                ]);
                data.emails = await emailsOf(items.items);
                data.processors = procs.processors;
                data.steps = steps;
                data.troubles = found;
                data.counts = counts.filter((c) => c.count);
                data.items = items.items;
                data.ready = true;
            } catch (err) {
                fail(err);
            }
            data.loading = false;
        }
        load();

        const checklist = () => [
            t.p({ className: "m-b-base" }, "Sell subscriptions and one-time purchases from your app. This is what it needs first."),
            t.div({ className: "list" }, ...data.steps.map((s, i) => t.div({ className: "list-item" },
                t.i({ className: s.done ? "ri-checkbox-circle-fill txt-success" : "ri-checkbox-blank-circle-line txt-hint", ariaHidden: true }),
                stacked(
                    t.div(null, t.strong(null, `${i + 1}. ${s.title}`), s.done ? hint(" (done)") : null),
                    t.div({ className: "txt-hint" }, s.text)),
                !s.done && s.href ? t.a({ href: s.href, className: "btn sm secondary" }, t.span({ className: "txt" }, s.label)) : null))),
        ];
        return layout({ crumbs: ["Billing", "Overview"], refresh: load },
            () => {
                if (!data.ready) return data.loading ? loader() : null;
                const next = data.steps.find((s) => !s.done);
                if (!data.items.length && next) return checklist();
                if (!data.items.length) {
                    return t.div(null,
                        t.h6(null, "Nobody has bought anything yet"),
                        t.p({ className: "txt-hint" }, "Everything is set up. Your app starts a checkout with a SKU's key. ",
                            t.a({ href: "https://pocketone.dev/docs/billing/checkout", target: "_blank", rel: "noopener noreferrer", className: "link-primary" }, "How to sell")));
                }
                return [
                    next ? t.div({ className: "alert info m-b-base" }, "New customers can't check out yet. Next: ",
                        next.href ? t.a({ href: next.href }, next.title.toLowerCase()) : next.title.toLowerCase(), ".") : null,
                    t.div({ className: "flex flex-wrap gap-10 m-b-base" }, ...data.counts.map((c) =>
                        t.a({ href: "#/billing/customers?status=" + c.status, className: "btn secondary" },
                            t.span({ className: "txt" }, c.title), t.strong(null, String(c.count))))),
                    data.troubles.length ? t.div({ className: "m-b-base" },
                        t.h6({ className: "m-b-sm" }, "Needs attention"),
                        t.div({ className: "list" }, ...data.troubles.map((x) => t.a({ href: x.href, className: "list-item handle" },
                            label("danger", String(x.count)),
                            stacked(t.div(null, t.strong(null, x.title)), t.div({ className: "txt-hint" }, x.text)),
                            t.i({ className: "ri-arrow-right-line txt-hint", ariaHidden: true }))))) : null,
                    t.h6({ className: "m-b-sm" }, "Latest changes"),
                    itemsTable(data),
                ];
            });
    });

    // Customers
    // ---------------------------------------------------------------

    // itemsTable lists item records (from the records API: snake_case fields)
    const itemsTable = (data, empty = () => "No items.") => table(data, ["Customer", "What", "Status", "Renews or ends", "Changed"], (it) => row(
        () => (window.location.hash = customerHref(it.owner_collection, it.owner)),
        cell("Customer", t.span({ className: "txt-bold" }, it.email || data.emails[`${it.owner_collection}/${it.owner}`] || it.owner)),
        cell("What", t.div(null, it.sku, it.quantity > 1 ? ` × ${it.quantity}` : "",
            t.div({ className: "txt-hint txt-sm" }, kinds[it.kind], it.processor ? ` · ${titleOf(data.processors, it.processor)}` : ""))),
        cell("Status", statusLabel(it.status)),
        cell("Renews or ends", date(it.ends_at || it.renews_at)),
        cell("Changed", date(it.updated)),
    ), empty);

    // openGrant gives a SKU without a payment. Without an account in to, the form asks for one.
    async function openGrant({ to = null, onsave }) {
        let skus, collection;
        try {
            skus = await app.pb.collection(SKUS).getFullList({ sort: "sort,key", requestKey: null });
            collection = to?.collection || (await settings())?.ownerCollection || "users";
        } catch (err) {
            return fail(err);
        }
        if (!skus.length) return app.toasts.info("Add a SKU first, then grant it.");
        const data = store({ to, sku: "", quantity: 1, note: "" });
        const state = store({ busy: false, dirty: false });
        const modal = formModal({
            title: to ? `Grant a SKU to ${to.name}` : "Grant a SKU", save: "Next", state,
            // the question comes next; the grant closes both
            submit: () => {
                if (!data.to) return app.toasts.error("Choose an account."), false;
                if (!isWhole(data.quantity)) return app.toasts.error("The quantity is a whole number, 1 or more."), false;
                const n = Number(data.quantity);
                const sku = skus.find((s) => s.key === data.sku);
                const gives = Object.entries(sku.grants || {}).map(([k, v]) => `${k} ${v * n}`).join(", ");
                ask(`Give ${data.to.name} ${sku.key}${n > 1 ? ` × ${n}` : ""} without a payment?`,
                    gives ? `They get ${gives} until you revoke it.` : "This SKU grants nothing, so it only shows on their page.",
                    "Grant", async () => {
                        await call("grant", { ownerCollection: data.to.collection, owner: data.to.id, sku: sku.key, quantity: n, note: data.note.trim() });
                        app.toasts.success("Granted.");
                        state.dirty = false;
                        app.modals.close(modal);
                        onsave?.(data.to);
                    });
                return false;
            },
        },
            to ? null : wideCol(t.div({ className: "flex gap-10" },
                t.div({ className: "m-r-auto" }, () => (data.to ? [t.strong(null, data.to.name), hint(" ", data.to.id)] : hint("No account chosen."))),
                button("Choose an account", () => app.modals.openRecordsPicker({
                    collection,
                    maxSelect: 1,
                    btnText: "Choose",
                    selectedIds: data.to ? [data.to.id] : [],
                    onselect: (records) => (data.to = records[0] ? { collection, id: records[0].id, name: records[0].email || records[0].id } : null),
                }), "sm secondary"))),
            t.div({ className: "col-lg-8" }, field("SKU", t.select({ required: true, onchange: (e) => (data.sku = e.target.value) },
                t.option({ value: "" }, "Choose…"),
                ...skus.map((s) => t.option({ value: s.key }, s.name && s.name !== s.key ? `${s.name} (${s.key})` : s.key))))),
            t.div({ className: "col-lg-4" }, field("Quantity", t.input({ type: "number", min: 1, step: 1, required: true, value: 1, oninput: (e) => (data.quantity = e.target.value) }))),
            wideCol(field("Note", t.input({ type: "text", placeholder: "Why, for whoever looks at it later", maxLength: 2000, oninput: (e) => (data.note = e.target.value) }))),
        );
    }

    app.routes.superuserOnly("#/billing/customers", (route) => {
        app.store.title = "Billing customers";
        const data = store({
            loading: true, items: [], emails: {}, processors: [], total: null, page: 1, accounts: [],
            search: route.query.search?.[0] || "", status: route.query.status?.[0] || "",
        });
        let collection; // of the accounts that buy
        let latest = 0;
        async function load(more = false) {
            const run = ++latest;
            const q = data.search.trim();
            data.loading = true;
            if (!more) app.utils.replaceHashQueryParams({ search: q, status: data.status });
            try {
                collection ||= Promise.all([settings(), call("processors")]).then(([s, p]) => {
                    data.processors = p.processors;
                    return s?.ownerCollection || "users";
                });
                const coll = await collection;
                let accounts = [];
                const parts = [];
                if (q) {
                    accounts = (await list(coll, 1, 30, { filter: app.pb.filter("email ~ {:q} || id = {:q}", { q }), fields: "id,email", skipTotal: true })).items;
                    parts.push("(" + [
                        app.pb.filter("email ~ {:q} || owner = {:q} || external_id = {:q} || customer = {:q} || sku = {:q}", { q }),
                        ...(accounts.length ? [anyOf("owner", accounts.map((a) => a.id))] : []),
                    ].join(" || ") + ")");
                }
                if (data.status) parts.push(app.pb.filter("status = {:s}", { s: data.status }));
                const page = more ? data.page + 1 : 1;
                const found = await list(ITEMS, page, PER_PAGE, { sort: "-updated,id", filter: parts.join(" && ") });
                const emails = await emailsOf(found.items);
                // the accounts a search finds that have no items at all
                let none = [];
                if (accounts.length && !data.status && !more) {
                    const bought = await app.pb.collection(ITEMS).getFullList({ filter: anyOf("owner", accounts.map((a) => a.id)), fields: "owner", requestKey: null });
                    const owners = new Set(bought.map((it) => it.owner));
                    none = accounts.filter((a) => !owners.has(a.id)).map((a) => ({ ...a, collection: coll }));
                }
                if (run !== latest) return;
                data.emails = more ? { ...data.emails, ...emails } : emails;
                data.items = more ? [...data.items, ...found.items] : found.items;
                data.total = found.totalItems;
                data.page = page;
                if (!more) data.accounts = none;
            } catch (err) {
                if (run === latest) {
                    collection = null;
                    fail(err);
                }
            }
            if (run === latest) data.loading = false;
        }
        load();
        const grant = () => openGrant({ onsave: (to) => (window.location.hash = customerHref(to.collection, to.id)) });
        return layout({
            crumbs: ["Billing", "Customers"], wide: true, refresh: () => load(), total: () => data.total,
            search: app.components.searchbar({
                placeholder: "Email, SKU, or an account, subscription, order or customer id",
                value: () => data.search,
                onsubmit: (v) => {
                    data.search = v;
                    load();
                },
            }),
            primary: [
                filterSelect("Status", [["", "Any status"], ...Object.keys(statusClass).map((s) => [s, words(s)])], () => data.status, (v) => {
                    data.status = v;
                    load();
                }),
                button("Grant a SKU", grant, "", "ri-add-line"),
            ],
        },
            t.div({ className: "page-table-wrapper" },
                itemsTable(data, () => (data.search || data.status ? "Nothing found." : "Nobody has bought anything yet.")),
                moreButton(data, load)),
            () => (data.accounts.length ? t.div({ className: "wrapper m-t-base m-b-base" },
                t.h6({ className: "m-b-sm" }, "Accounts that have bought nothing"),
                t.div({ className: "list" }, ...data.accounts.map((a) => t.a({ className: "list-item handle", href: customerHref(a.collection, a.id) },
                    t.div({ className: "content" }, a.email || a.id, a.email ? hint(" ", a.id) : null),
                    t.i({ className: "ri-arrow-right-line txt-hint", ariaHidden: true }))))) : null));
    });

    // One customer
    // ---------------------------------------------------------------

    const prorations = {
        now: "The difference is charged or credited now.",
        next_period: "The difference goes on the next invoice.",
        none: "The difference isn't charged. The new amount starts with the next period.",
    };

    app.routes.superuserOnly("#/billing/customers/{coll}/{id}", (route) => {
        const coll = route.params.coll;
        const id = route.params.id;
        app.store.title = "Billing customer";
        const data = store({
            loading: true, ready: false, account: null, items: [], totals: {}, sources: [], processors: [],
            get name() {
                return data.account?.email || id;
            },
        });

        async function load() {
            data.loading = true;
            try {
                const [account, items, ent, procs] = await Promise.all([
                    app.pb.collection(coll).getOne(id, { requestKey: null }).catch((err) => {
                        if (err.status !== 404) throw err; // a deleted account's items are still there
                        return null;
                    }),
                    get("items", { collection: coll, owner: id }),
                    get("entitlements", { collection: coll, owner: id }),
                    call("processors"),
                ]);
                data.account = account;
                data.processors = procs.processors;
                data.totals = ent.totals || {};
                data.sources = ent.sources || [];
                data.items = items.items || [];
                data.ready = true;
            } catch (err) {
                fail(err);
            }
            data.loading = false;
        }
        load();

        const givesOf = (it) => data.sources.filter((s) => s.item === it.id).map((s) => `${s.name} ${s.amount}`).join(", ");
        const loses = (it) => (givesOf(it) ? `${data.name} loses ${givesOf(it)} right away.` : `It gives ${data.name} nothing now.`);
        const done = (text) => {
            app.toasts.success(text);
            load();
        };

        async function refund(it, at, close) {
            const what = it.kind === "subscription" ? "the latest payment" : "this order";
            let title = `Refund ${what} in full?`;
            let amount;
            try {
                const r = await send(SCREENS + "refundable", undefined, { item: it.id });
                if (r.amount > 0 && r.paid) {
                    title = `Refund ${money(r.amount, r.currency)}?`;
                    amount = it.status === "partially_refunded"
                        ? `They paid ${money(r.amount, r.currency)}. Part of it was refunded already, so this refunds the rest.`
                        : `That's what they paid for this order.`;
                } else if (r.amount > 0) {
                    title = `Refund about ${money(r.amount, r.currency)}?`;
                    amount = `That's the price${it.quantity > 1 ? ` × ${it.quantity}` : ""} now. Tax, discounts or a change mid-period can make the latest payment different, and all of it is refunded.`;
                }
            } catch { /* say that the amount isn't known */ }
            ask(title, [
                `${at} is asked to refund ${what} in full.${it.kind === "subscription" ? " This doesn't cancel the subscription." : ""}`,
                amount || `${at} didn't say how much that is. Look it up there first.`,
                `A refund can't be undone. ${at} may have to approve it first. The item changes when ${at} tells the app about it.`,
            ], "Refund", async () => {
                const r = await call("refund", { item: it.id });
                close();
                done(r.status === "done" ? "Refunded." : `Refund pending: ${at} has to approve it.`);
            });
        }

        function changeQuantity(it, at, close) {
            const form = store({ quantity: it.quantity, proration: "" });
            settings().then((s) => (form.proration = prorations[s?.proration] || ""));
            formModal({
                title: "Change quantity", className: "popup sm", save: "Change",
                submit: async () => {
                    if (!isWhole(form.quantity)) return app.toasts.error("The quantity is a whole number, 1 or more."), false;
                    const n = Number(form.quantity);
                    if (n === it.quantity) return app.toasts.error(`The quantity is ${n} already.`), false;
                    await call("quantity", { item: it.id, quantity: n });
                    close();
                    done(`The quantity is ${n}.`);
                },
            },
                wideCol(t.p(null, `The quantity of ${it.sku} is ${it.quantity} now. ${at} bills for the new one, and what it gives changes with it. `, () => form.proration)),
                wideCol(field("Quantity", t.input({ type: "number", min: 1, step: 1, required: true, autofocus: true, value: it.quantity, oninput: (e) => (form.quantity = e.target.value) }))));
        }

        // actionsOf are the buttons for one billing/v1 Item (camelCase fields). Each asks first; close closes the item's modal.
        function actionsOf(it, close) {
            const at = titleOf(data.processors, it.processor);
            const run = (title, say, yes, op, body, text) => ask(title, say, yes, async () => {
                const r = await call(op, { item: it.id, ...body });
                close();
                done(typeof text === "function" ? text(r) : text);
            });
            const out = [];
            if (it.kind === "subscription" && it.status !== "ended") {
                if (it.status === "cancelling") {
                    out.push(button("Resume", () => run(`Resume ${it.sku}?`,
                        `The subscription goes on, and ${at} charges for it again ${it.endsAt ? "on " + day(it.endsAt) : "when the period ends"}.`,
                        "Resume", "resume", {}, "Resumed."), "sm secondary"));
                } else {
                    out.push(button("Cancel at period end", () => run(`Cancel ${it.sku} at the end of the period?`,
                        `${data.name} keeps it until the paid period ends${it.renewsAt ? " on " + day(it.renewsAt) : ""}, and ${at} doesn't charge for it again. You can resume it until then.`,
                        "Cancel at period end", "cancel", { atPeriodEnd: true }, "It ends with the paid period."), "sm secondary"));
                }
                out.push(button("Change quantity", () => changeQuantity(it, at, close), "sm secondary"));
                out.push(button("Cancel now", () => run(`Cancel ${it.sku} now?`, [
                    `${at} ends the subscription now and doesn't charge for it again. ${loses(it)}`,
                    "It can't be resumed. This doesn't ask for a refund.",
                ], "Cancel now", "cancel", { atPeriodEnd: false }, "Cancelled."), "sm danger"));
            }
            if (it.kind !== "manual") {
                out.push(button("Sync", () => run(`Read this ${it.kind} from ${at} again?`,
                    `If its status, quantity, plan or dates differ there, it's saved here, and what ${data.name} has changes with it. Nothing is charged.`,
                    "Sync", "sync", {}, (r) => `Synced: ${words(r.status).toLowerCase()}, quantity ${r.quantity}.`), "sm secondary"));
                if (it.status !== "refunded") out.push(button("Refund", () => refund(it, at, close), "sm danger"));
            } else if (it.active) {
                out.push(button("Revoke", () => run(`Revoke ${it.sku}?`, `This ends the grant now. ${loses(it)}`, "Revoke", "revoke", {}, "Revoked."), "sm danger"));
            }
            return out;
        }

        function openItem(it) {
            const copyable = (v) => (v ? t.span(null, t.span({ className: "txt-code" }, v), " ", app.components.copyButton(v)) : null);
            const modal = t.div({ className: "modal popup", onafterclose: (el) => el?.remove() },
                t.header({ className: "modal-header" }, t.h5(null, it.sku, it.quantity > 1 ? ` × ${it.quantity}` : "")),
                t.div({ className: "modal-content" },
                    details([
                        ["Status", statusLabel(it.status)],
                        ["Kind", kinds[it.kind]],
                        ["Gives now", givesOf(it) || hint("Nothing")],
                        ["Quantity", String(it.quantity)],
                        ["Renews", it.renewsAt ? date(it.renewsAt, false) : null],
                        [it.status === "ended" ? "Ended" : "Ends", it.endsAt ? date(it.endsAt, false) : null],
                        ["Processor", it.processor ? titleOf(data.processors, it.processor) : null],
                        [it.kind === "order" ? "Order id" : "Subscription id", copyable(it.externalId)],
                        ["Customer id", copyable(it.customer)],
                        ["Note", it.note],
                    ]),
                    t.div({ className: "flex flex-wrap gap-10 m-t-base" }, ...actionsOf(it, () => app.modals.close(modal)))),
                t.footer({ className: "modal-footer" },
                    t.button({ type: "button", className: "btn transparent m-r-auto", onclick: () => app.modals.close(modal) }, t.span({ className: "txt" }, "Close"))));
            openModal(modal);
        }

        const grant = () => openGrant({ to: { collection: coll, id, name: data.name }, onsave: load });
        return layout({
            crumbs: [t.a({ href: "#/billing/customers" }, "Customers"), () => data.name],
            refresh: load,
            primary: [
                () => (data.account ? button("Open the account", () => app.modals.openRecordPreview(JSON.parse(JSON.stringify(data.account))), "secondary", "ri-user-line") : null),
                () => (data.account ? button("Grant a SKU", grant, "", "ri-add-line") : null),
            ],
        },
            () => {
                if (!data.ready) return data.loading ? loader() : null;
                const totals = Object.entries(data.totals);
                return [
                    data.account ? null : t.div({ className: "alert warning m-b-base" },
                        data.items.length ? "This account was deleted. Its items are still here." : "There's no such account."),
                    data.items.length ? t.div({ className: "flex flex-wrap gap-10 m-b-base" },
                        ...(totals.length
                            ? [t.span(null, "Has now:"), ...totals.map(([k, v]) => label("info", `${k} ${v}`))]
                            : [hint("Nothing they have gives them anything now.")])) : null,
                ];
            },
            () => (data.ready ? table(data, ["Item", "Status", "Renews or ends", "Gives now"], (it) => row(() => openItem(it),
                cell("Item", t.div(null, t.strong(null, it.sku), it.quantity > 1 ? ` × ${it.quantity}` : "",
                    t.div({ className: "txt-hint txt-sm" }, kinds[it.kind], it.processor ? ` · ${titleOf(data.processors, it.processor)} ${it.externalId || ""}` : ""),
                    it.note ? t.div({ className: "txt-hint txt-sm" }, "Note: " + it.note) : null)),
                cell("Status", statusLabel(it.status)),
                cell("Renews or ends", date(it.endsAt || it.renewsAt)),
                cell("Gives now", givesOf(it) || hint("Nothing")),
            ), () => "They have bought nothing yet. You can give them a SKU without a payment.") : null));
    });

    // SKUs
    // ---------------------------------------------------------------

    const idExample = { stripe: "price_...", paddle: "pri_...", creem: "prod_..." };

    // priceLines are a SKU's prices as billing/v1's check found them (undefined: still checking)
    function priceLines(checks, procs) {
        if (!checks) return [hint("Checking…")];
        if (!checks.length) return [hint("No price yet, so it can't be bought.")];
        const lines = checks.map((c) => t.div({ className: "flex flex-wrap gap-5" },
            c.ok ? label("", c.amount ? money(c.amount, c.currency) : "OK") : label("danger", "Wrong"),
            t.span(null, titleOf(procs, c.processor)),
            c.sells ? null : hint("renewals only"),
            hint([c.name, c.price].filter(Boolean).join(" · ")),
            c.ok ? null : t.div({ className: "txt-danger block" }, c.message)));
        if (!checks.some((c) => c.sells)) lines.push(hint("No price for new checkouts, so it can't be bought."));
        return lines;
    }

    const setPrice = (processor, sku, price) => send(SCREENS + "price", { processor, sku, price });

    function openPrice(sku, procs, onsave) {
        const priced = procs.filter((p) => p.skuCollection);
        if (!priced.length) return app.toasts.info("Connect a payment processor first, in Billing → Settings.");
        const form = store({ processor: (priced.find((p) => p.configured) || priced[0]).name, price: "" });
        formModal({
            title: "Add a price", className: "popup sm", save: "Add",
            submit: async () => {
                await setPrice(form.processor, sku.key, form.price);
                app.toasts.success("Added the price.");
                onsave();
            },
        },
            wideCol(t.p(null, `Make the price at the processor first, then copy its id here. New checkouts of ${sku.name || sku.key} use it from then on. Subscriptions bought at an older price keep renewing at that one.`)),
            wideCol(field("Processor", t.select({ onchange: (e) => (form.processor = e.target.value) },
                ...priced.map((p) => t.option({ value: p.name, selected: p.name === form.processor }, short(p) + (p.configured ? "" : " (not connected)")))))),
            wideCol(field("Price id", t.input({
                type: "text", className: "txt-code", required: true, autofocus: true,
                placeholder: () => idExample[form.processor] || "", oninput: (e) => (form.price = e.target.value),
            }))));
    }

    async function deleteSKU(sku, ondelete) {
        let n;
        try {
            n = await count(ITEMS, app.pb.filter("sku = {:key} && status != 'ended' && status != 'refunded'", { key: sku.key }));
        } catch (err) {
            return fail(err);
        }
        const gives = grantsText(sku.grants);
        ask(`Delete the SKU ${sku.name || sku.key}?`, [
            "It can't be bought any more, and this can't be undone.",
            n ? `${n === 1 ? "1 item that hasn't ended has" : `${n} items that haven't ended have`} this SKU. Whoever has one stops getting what it grants${gives ? ` (${gives} for each unit)` : ""}. Subscriptions aren't cancelled, so they're still charged.` : null,
            "To stop selling it and leave buyers alone, turn off On sale instead. Its prices at the processors aren't deleted with it.",
        ], "Delete", async () => {
            await app.pb.collection(SKUS).delete(sku.id, { requestKey: null });
            app.toasts.success("Deleted the SKU.");
            ondelete();
        });
    }

    // openSKU is a SKU's form (sku null: a new one). onsave runs after any change, its prices included.
    function openSKU(sku, procs, onsave) {
        const form = store({
            name: sku?.name || "", key: sku?.key || "", kind: sku?.kind || "subscription", description: sku?.description || "",
            sort: sku?.sort || 0, active: sku ? !!sku.active : true, prices: {}, checks: undefined,
            grants: Object.entries(sku?.grants || {}).map(([k, v]) => `${k} ${v}`).join("\n"),
        });
        const connected = procs.filter((p) => p.configured && p.skuCollection);
        const text = (key, props) => t.input({ type: "text", name: key, value: form[key], oninput: (e) => (form[key] = e.target.value), ...props });

        async function check() {
            form.checks = undefined;
            try {
                form.checks = (await call("check", { sku: sku.key })).prices;
            } catch (err) {
                form.checks = [];
                fail(err);
            }
        }
        if (sku) check();

        // "instances 1" on each line
        function grants() {
            const out = {};
            for (const line of form.grants.split("\n").map((l) => l.trim()).filter(Boolean)) {
                const m = line.match(/^(.*\S)\s+(-?\d+)$/);
                if (!m) throw new Error(`"${line}" isn't a name and a whole number, such as instances 1.`);
                out[m[1]] = Number(m[2]);
            }
            return out;
        }

        async function submit() {
            app.store.errors = null;
            const body = { name: form.name.trim(), key: form.key.trim(), kind: form.kind, description: form.description.trim(), sort: Number(form.sort) || 0, active: form.active };
            try {
                body.grants = grants();
            } catch (err) {
                app.toasts.error(err.message);
                return false;
            }
            if (sku) {
                const now = await app.pb.collection(SKUS).getOne(sku.id, { requestKey: null });
                if (now.updated !== sku.updated) {
                    app.toasts.error("Someone changed this SKU while you had it open. Close it and open it again to see how it is now.");
                    return false;
                }
                await app.pb.collection(SKUS).update(sku.id, body, { requestKey: null });
                app.toasts.success("Saved the SKU.");
                onsave();
                return;
            }
            const made = await app.pb.collection(SKUS).create(body, { requestKey: null });
            // the SKU is there now: a price that fails is added from its list row
            for (const [name, price] of Object.entries(form.prices)) {
                if (!price.trim()) continue;
                try {
                    await setPrice(name, made.key, price);
                } catch (err) {
                    app.toasts.error(`The SKU is saved without its ${titleOf(procs, name)} price: ${err.message}`);
                    onsave();
                    return;
                }
            }
            app.toasts.success("Added the SKU.");
            onsave();
        }

        const menuId = "billing_" + app.utils.randomString();
        const activeId = "billing_" + app.utils.randomString();
        const modal = formModal({
            title: sku ? "Edit SKU" : "New SKU", className: "", save: sku ? "Save changes" : "Create", submit,
            menu: sku ? [
                t.button({ type: "button", className: "btn sm circle transparent m-l-auto", title: "More options", ariaLabel: "More options", "html-popovertarget": menuId },
                    t.i({ className: "ri-more-line", ariaHidden: true })),
                t.div({ id: menuId, className: "dropdown", popover: "auto" }, (el) => t.button({
                    type: "button",
                    className: "dropdown-item txt-danger",
                    onclick: () => {
                        el.hidePopover();
                        deleteSKU(sku, () => {
                            app.modals.close(modal, true);
                            onsave();
                        });
                    },
                }, t.i({ className: "ri-delete-bin-7-line", ariaHidden: true }), t.span({ className: "txt" }, "Delete"))),
            ] : null,
            after: sku ? t.div({ className: "m-t-base" },
                t.div({ className: "flex gap-10 m-b-sm" },
                    t.h6({ className: "m-r-auto" }, "Prices"),
                    button("Check again", check, "sm transparent secondary"),
                    button("Add a price", () => openPrice(sku, procs, () => {
                        check();
                        onsave();
                    }), "sm secondary", "ri-add-line")),
                t.div(null, () => priceLines(form.checks, procs))) : null,
        },
            wideCol(field("Name", text("name", { placeholder: "Pro, monthly", autofocus: !sku }))),
            halfCol(field("SKU", text("key", { required: true, className: "txt-code", placeholder: "pro.month" }), sku
                ? "Items and prices keep the old name when you change it here, so they stop matching this SKU."
                : "The name your code uses: lowercase letters, digits, dots, dashes and underscores.")),
            halfCol(field("Kind", t.select({ name: "kind", onchange: (e) => (form.kind = e.target.value) },
                t.option({ value: "subscription", selected: form.kind === "subscription" }, "Subscription: renews"),
                t.option({ value: "order", selected: form.kind === "order" }, "One-time purchase")))),
            wideCol(field("Grants", t.textarea({ name: "grants", rows: 3, className: "txt-code", placeholder: "instances 1", value: form.grants, oninput: (e) => (form.grants = e.target.value) }),
                "What one unit gives: a name and a whole number on each line.")),
            wideCol(t.div({ className: "field" },
                t.input({ id: activeId, type: "checkbox", className: "switch", checked: form.active, onchange: (e) => (form.active = e.target.checked) }),
                t.label({ htmlFor: activeId }, t.span({ className: "txt" }, "On sale"))),
                t.div({ className: "field-help" }, "People who bought it earlier keep it either way.")),
            sku ? null : connected.length
                ? connected.map((p) => wideCol(field(`${short(p)} price id`, t.input({ type: "text", className: "txt-code", placeholder: idExample[p.name] || "", oninput: (e) => (form.prices[p.name] = e.target.value) }),
                    `Make the price at ${short(p)} first, then copy its id here. You can also do this later.`)))
                : wideCol(t.div({ className: "alert info" }, "To give it a price, ", t.a({ href: "#/billing/settings" }, "connect a payment processor"), " first.")),
            wideCol(t.details({ className: "accordion" },
                t.summary(null, "More options"),
                t.div({ className: "grid" },
                    wideCol(field("Description", t.textarea({ name: "description", rows: 2, value: form.description, oninput: (e) => (form.description = e.target.value) }))),
                    wideCol(field("Sort", t.input({ type: "number", step: 1, name: "sort", value: form.sort, oninput: (e) => (form.sort = e.target.value) }), "Lower comes first."))))));
    }

    app.routes.superuserOnly("#/billing/skus", (route) => {
        app.store.title = "Billing SKUs";
        const data = store({ loading: true, items: [], processors: [], checks: {}, total: null });
        let loads = 0;
        // each SKU's prices at every processor, checked there
        async function check(key, run) {
            let prices;
            try {
                prices = (await call("check", { sku: key })).prices;
            } catch (err) {
                prices = [{ ok: false, message: err.message, processor: "", sells: true }];
            }
            if (run === loads) data.checks[key] = prices;
        }
        async function load() {
            const run = ++loads;
            data.loading = true;
            try {
                const [items, procs] = await Promise.all([
                    app.pb.collection(SKUS).getFullList({ sort: "sort,key", requestKey: null }),
                    call("processors"),
                ]);
                if (run !== loads) return;
                data.checks = {};
                data.processors = procs.processors;
                data.items = items;
                data.total = items.length;
                items.forEach((s) => check(s.key, run));
            } catch (err) {
                fail(err);
            }
            data.loading = false;
        }
        const plain = (v) => JSON.parse(JSON.stringify(v));
        const open = (sku) => openSKU(sku && plain(sku), plain(data.processors), load);
        load().then(() => {
            if (!route.query.new) return;
            app.utils.replaceHashQueryParams({ new: "" });
            open(null);
        });

        const menuId = "billing_" + app.utils.randomString();
        return layout({
            crumbs: ["Billing", "SKUs"], wide: true, refresh: load, total: () => data.total,
            primary: [
                () => (data.processors.some((p) => p.skuCollection)
                    ? t.button({ type: "button", className: "btn secondary", "html-popovertarget": menuId }, t.span({ className: "txt" }, "All prices"), t.i({ className: "ri-arrow-drop-down-line", ariaHidden: true }))
                    : null),
                t.div({ id: menuId, className: "dropdown", popover: "auto" }, () => data.processors.filter((p) => p.skuCollection).map((p) =>
                    t.a({ className: "dropdown-item", href: "#/collections?collection=" + p.skuCollection }, t.span({ className: "txt" }, `${short(p)} prices`)))),
                button("New SKU", () => open(null), "", "ri-add-line"),
            ],
        },
            t.div({ className: "page-table-wrapper" }, table(data, ["SKU", "Kind", "Grants", "Prices", "On sale"], (s) => row(() => open(s),
                cell("SKU", t.div(null, t.strong(null, s.name || s.key), s.name ? t.div({ className: "txt-hint txt-sm txt-code" }, s.key) : null)),
                cell("Kind", s.kind === "order" ? "One-time purchase" : "Subscription"),
                cell("Grants", grantsText(s.grants) || hint("Nothing")),
                cell("Prices", t.div(null, () => priceLines(data.checks[s.key], data.processors))),
                cell("On sale", s.active ? label("success", "On sale") : label("", "Not on sale")),
            ), () => "No SKUs yet. A SKU says what it gives the buyer and what it costs.")));
    });

    // Events
    // ---------------------------------------------------------------

    function openEvent(e, at) {
        async function openCustomer() {
            try {
                const it = await app.pb.collection(ITEMS).getOne(e.item, { requestKey: null });
                app.modals.close(modal, true);
                window.location.hash = customerHref(it.owner_collection, it.owner);
            } catch (err) {
                if (err.status === 404) app.toasts.error("Its item isn't there any more.");
                else fail(err);
            }
        }
        const modal = t.div({ className: "modal", onafterclose: (el) => el?.remove() },
            t.header({ className: "modal-header" }, t.h5(null, e.type || e.kind)),
            t.div({ className: "modal-content" },
                e.error ? t.div({ className: "alert danger m-b-base" }, t.p({ className: "txt-bold" }, e.error),
                    t.p(null, `The app answered this with an error, so ${at} sends it again.`)) : null,
                details([
                    ["When", date(e.created, false)],
                    ["Processor", at],
                    ["About", t.span({ className: "txt-code" }, e.about)],
                    ["Result", e.result],
                    ["Kind", e.kind],
                    ["Event id", e.event_id ? t.span(null, t.span({ className: "txt-code" }, e.event_id), " ", app.components.copyButton(e.event_id)) : null],
                ])),
            t.footer({ className: "modal-footer" },
                t.button({ type: "button", className: "btn transparent m-r-auto", onclick: () => app.modals.close(modal) }, t.span({ className: "txt" }, "Close")),
                e.item ? button("Open the customer", openCustomer, "secondary") : null));
        openModal(modal);
    }

    app.routes.superuserOnly("#/billing/events", (route) => {
        app.store.title = "Billing events";
        const data = store({
            loading: true, items: [], processors: [], total: null, errors: null, page: 1,
            search: route.query.search?.[0] || "", processor: route.query.processor?.[0] || "", errorsOnly: !!route.query.errors?.[0],
        });
        let latest = 0;
        async function load(more = false) {
            const run = ++latest;
            const q = data.search.trim();
            data.loading = true;
            if (!more) app.utils.replaceHashQueryParams({ search: q, processor: data.processor, errors: data.errorsOnly ? "1" : "" });
            const parts = [];
            if (q) parts.push(app.pb.filter("(type ~ {:q} || kind ~ {:q} || about ~ {:q} || event_id = {:q} || result ~ {:q} || error ~ {:q})", { q }));
            if (data.processor) parts.push(app.pb.filter("processor = {:p}", { p: data.processor }));
            const errors = [...parts, "error != ''"].join(" && ");
            const page = more ? data.page + 1 : 1;
            try {
                const [found, failed, procs] = await Promise.all([
                    list(EVENTS, page, PER_PAGE, { sort: "-created,id", filter: data.errorsOnly ? errors : parts.join(" && ") }),
                    more ? data.errors : count(EVENTS, errors),
                    more ? null : call("processors"),
                ]);
                if (run !== latest) return;
                if (procs) data.processors = procs.processors;
                data.errors = failed;
                data.items = more ? [...data.items, ...found.items] : found.items;
                data.total = found.totalItems;
                data.page = page;
            } catch (err) {
                if (run === latest) fail(err);
            }
            if (run === latest) data.loading = false;
        }
        load();
        const change = (key) => (v) => {
            data[key] = v;
            load();
        };
        return layout({
            crumbs: ["Billing", "Events"], wide: true, refresh: () => load(), total: () => data.total,
            search: app.components.searchbar({ placeholder: "Type, order or subscription id, or what it says", value: () => data.search, onsubmit: change("search") }),
            primary: [
                () => (data.processors.length > 1
                    ? filterSelect("Processor", [["", "Any processor"], ...data.processors.map((p) => [p.name, short(p)])], () => data.processor, change("processor"))
                    : null),
                t.button({ type: "button", ariaPressed: () => String(data.errorsOnly), className: () => `btn ${data.errorsOnly ? "danger" : "secondary"}`, onclick: () => change("errorsOnly")(!data.errorsOnly) },
                    t.span({ className: "txt" }, () => `Errors only${data.errors ? ` (${data.errors})` : ""}`)),
            ],
        },
            t.div({ className: "page-table-wrapper" },
                table(data, ["Event", "About", "Result", "Processor", "When"], (e) => row(() => openEvent(JSON.parse(JSON.stringify(e)), titleOf(data.processors, e.processor)),
                    cell("Event", t.span({ className: "txt-bold" }, e.type || e.kind)),
                    cell("About", hint(e.about)),
                    cell("Result", e.error ? t.span({ className: "txt-danger" }, app.utils.truncate(e.error, 200)) : app.utils.truncate(e.result, 200)),
                    cell("Processor", titleOf(data.processors, e.processor)),
                    cell("When", date(e.created)),
                ), () => (data.search || data.processor || data.errorsOnly ? "Nothing found." : "No webhooks yet. They arrive when someone buys.")),
                moreButton(data, load)));
    });

    // Settings: the processors, comparing with them, then billing's settings/v1 section
    // ---------------------------------------------------------------

    // openCompare reads every item from its processor again: first what would change, then the change
    function openCompare() {
        const data = store({ busy: false, result: null, owners: {} });
        async function compare(dryRun) {
            data.busy = true;
            try {
                const r = await call("reconcile", { dryRun });
                const ids = [...new Set([...(r.changed || []), ...(r.errors || [])].slice(0, 200).map((x) => x.item))];
                const owners = {};
                for (let i = 0; i < ids.length; i += 50) {
                    const found = await list(ITEMS, 1, 50, { filter: anyOf("id", ids.slice(i, i + 50)), fields: "id,owner,owner_collection,email,sku" });
                    for (const it of found.items) owners[it.id] = it;
                }
                data.owners = owners;
                data.result = { dryRun, checked: r.checked, changed: r.changed || [], errors: r.errors || [] };
            } catch (err) {
                fail(err);
            }
            data.busy = false;
        }
        const who = (id) => {
            const it = data.owners[id];
            return it ? t.a({ href: customerHref(it.owner_collection, it.owner) }, `${it.email || it.owner} · ${it.sku}`) : id;
        };
        const lines = (rows, draw) => [
            ...rows.slice(0, 100).map((x) => t.li(null, who(x.item), ": ", draw(x))),
            rows.length > 100 ? t.li(null, `and ${rows.length - 100} more`) : null,
        ];
        const modal = t.div({ className: "modal popup", onbeforeclose: (_, forced) => (data.busy && !forced ? false : undefined), onafterclose: (el) => el?.remove() },
            t.header({ className: "modal-header" }, t.h5(null, "Compare with the processors")),
            t.div({ className: "modal-content" },
                t.p({ className: "m-t-0" }, "This reads everything that hasn't ended from its processor again. Where the status, quantity, plan or dates differ there, it saves the processor's, and what the customer has changes with it. Nothing is charged."),
                () => {
                    const r = data.result;
                    if (!r) return null;
                    const n = r.changed.length;
                    return t.div({ className: "content", ariaLive: "polite" },
                        t.div({ className: `alert ${n && r.dryRun ? "warning" : "success"}` },
                            !n ? `Checked ${r.checked}. Nothing is different.` : r.dryRun ? `Checked ${r.checked}. ${n} would change.` : `Checked ${r.checked}. ${n} changed.`),
                        n ? t.ul(null, ...lines(r.changed, (c) => `${c.before} → ${c.after}`)) : null,
                        r.errors.length ? t.div({ className: "alert danger" }, `${r.errors.length} couldn't be read.`) : null,
                        r.errors.length ? t.ul(null, ...lines(r.errors, (e) => e.error)) : null);
                }),
            t.footer({ className: "modal-footer" },
                t.button({ type: "button", className: "btn transparent m-r-auto", disabled: () => data.busy, onclick: () => app.modals.close(modal) }, t.span({ className: "txt" }, "Close")),
                t.button({ type: "button", className: () => `btn secondary ${data.busy ? "loading" : ""}`, disabled: () => data.busy, onclick: () => compare(true) },
                    t.span({ className: "txt" }, "See what would change")),
                t.button({ type: "button", className: "btn warning", disabled: () => data.busy || !data.result?.dryRun || !data.result.changed.length, onclick: () => compare(false) },
                    t.span({ className: "txt" }, "Change them"))));
        openModal(modal);
    }

    // Settings → Extensions links to these settings
    ((window.pocketone ||= {}).settingsPages ||= {}).billing = { title: "Billing", href: "#/billing/settings" };
    app.routes.superuserOnly("#/billing/settings", () => {
        app.store.title = "Billing settings";
        const data = store({ procs: null });
        const load = () => call("processors").then((p) => (data.procs = p)).catch(fail);
        load();
        const form = window.pocketone?.settings?.mount("billing");
        // the form says which processor takes checkouts
        document.addEventListener("mount:settingsSection:billing", (e) => e.detail.addEventListener("saved", load), { once: true });
        return layout({ crumbs: ["Billing", "Settings"] },
            t.h6({ className: "m-b-sm" }, "Payment processors"),
            () => {
                const p = data.procs;
                if (!p) return loader();
                if (!p.processors.length) {
                    return t.p({ className: "txt-hint m-b-base" }, "None installed. Add a processor extension (Stripe, Paddle or Creem) to this app's build. Until then you can still grant SKUs by hand.");
                }
                return t.div({ className: "list m-b-base" }, ...p.processors.map((x) => t.div({ className: "list-item" },
                    stacked(
                        t.div({ className: "flex flex-wrap gap-5" },
                            t.strong(null, short(x)),
                            x.configured ? label("success", "Connected") : label("warning", "Not connected"),
                            x.sandbox && x.configured ? label("info", "Test mode") : null,
                            x.name === p.checkout ? label("", "Takes checkouts") : null),
                        t.div({ className: "txt-hint txt-sm m-t-5" }, "Sales tax and disputes: ", x.merchantOfRecord ? `handled by ${short(x)}` : "handled by you"),
                        // no page of its own to show it on
                        x.setupUrl ? null : t.div({ className: "txt-hint txt-sm" }, "Webhook URL: ", t.code(null, x.webhookUrl), " ", app.components.copyButton(x.webhookUrl))),
                    x.setupUrl ? t.a({ href: x.setupUrl, className: "btn sm secondary" }, t.span({ className: "txt" }, x.configured ? "Settings" : "Connect")) : null)));
            },
            t.div({ className: "flex gap-10 m-b-base" },
                t.div({ className: "m-r-auto txt-hint" }, "Missed a webhook? Compare what's here with what the processors have."),
                button("Compare now", openCompare, "secondary")),
            t.hr(),
            form || t.p({ className: "txt-hint" }, "Settings need the settings/v1 provider (ext/settings)."));
    });

    // What a payment processor's own settings page shows under its form
    // ---------------------------------------------------------------

    /**
     * Adds the steps that connect a processor to the page of its settings (el, from mount:settingsSection:<name>).
     * steps(values) are { title, done, body: [...] }, from the section's values; events are the webhook's.
     */
    function processorSteps(el, name, steps) {
        const data = store({ info: null, values: null });
        async function load() {
            try {
                const [procs, section] = await Promise.all([call("processors"), send("/api/_c/settings/v1/get?extension=" + name)]);
                data.info = procs.processors.find((p) => p.name === name);
                data.values = section.values;
            } catch (err) {
                fail(err);
            }
        }
        load();
        el.addEventListener("saved", load);
        el.append(t.div({ className: "m-t-base" }, () => {
            if (!data.info || !data.values) return null;
            const all = steps(data.values);
            const next = all.findIndex((s) => !s.done);
            return [
                t.hr(),
                t.div({ className: "flex flex-wrap gap-5 m-b-sm" },
                    t.h6(null, `Connect ${short(data.info)}`),
                    data.info.configured ? label("success", "Connected") : label("warning", "Not connected"),
                    data.info.sandbox && data.info.configured ? label("info", "Test mode") : null),
                ...all.map((s, i) => t.details({ className: "accordion", open: i === next },
                    t.summary(null,
                        t.i({ className: s.done ? "ri-checkbox-circle-fill txt-success" : "ri-checkbox-blank-circle-line txt-hint", ariaHidden: true }),
                        t.span({ className: "txt" }, `${i + 1}. ${s.title}`),
                        s.done ? hint(" (done)") : null),
                    t.div({ className: "content" }, ...s.body))),
            ];
        }));
    }
    // eventList is the webhook events to turn on at the processor, to read or copy
    const eventList = (events) => t.div({ className: "m-t-sm" },
        t.div({ className: "flex gap-5" }, t.strong(null, `The ${events.length} events to turn on`), app.components.copyButton(events.join("\n"))),
        t.ul(null, ...events.map((e) => t.li(null, t.code(null, e)))));
    window.pocketone.billing = { processorSteps, eventList };
})();

// In PocketBase's own dashboard: the way to Superdash, and straight on to it for an account that chose it (../switch.go);
// and sign-in for the accounts of the collections that were let in, who see what their API rules leave them (../stock.go).
//
// Everything that takes the place of something of PocketBase's is in signInForm and limitedDashboard. A signed-in superuser
// has PocketBase's dashboard as it is. After an update of PocketBase, check those two.
{
    // what was asked for, before the dashboard goes to its own first page
    const asked = location.hash.startsWith("#/login") ? "" : location.hash;
    const SUPERUSERS = "_superusers";
    const account = () => (app.pb.authStore.isValid ? app.pb.authStore.record : null);
    const isUser = () => !!account() && account().collectionName != SUPERUSERS;
    const limited = isUser(); // a page load is for one kind of account

    const post = (body) => fetch(app.pb.buildURL("/_/switch"), {
        method: "POST",
        headers: account() ? { Authorization: app.pb.authStore.token } : {},
        body: new URLSearchParams(body),
    });
    // Sends a choice, or without one asks for the saved one. The answer says whether Superdash is to open, signed in, and
    // for anyone but a superuser what to show here.
    const ask = async (to) => {
        const res = await post(to ? { to } : {}), body = await res.json();
        if (!res.ok) throw Object.assign(new Error(body.message), { status: res.status });
        return body;
    };
    const open = (at) => {
        history.replaceState(null, "", location.pathname + at);
        location.reload();
    };

    // Follows the account's choice, and answers with what the server said when that's this dashboard.
    const followChoice = async () => {
        if (!account()) return;
        const classic = new URLSearchParams(location.search).get("classic");
        if (classic == "choose") { // from Superdash's sign-in page
            const said = await ask("stock");
            history.replaceState(null, "", location.pathname + location.hash);
            return said;
        }
        // ?classic is this dashboard on purpose. The mark stops a second try when the browser refuses the session's cookie;
        // Superdash removes it.
        const stay = classic !== null || sessionStorage.getItem("superdash");
        if (stay && !isUser()) return;
        const said = await ask();
        if (!said.superdash) return said;
        if (stay) return ask("stock");
        sessionStorage.setItem("superdash", "sent");
        open(asked);
    };

    let was = account()?.id;
    app.pb.authStore.onChange(() => {
        const now = account()?.id;
        if (!now && was) {
            const out = fetch(app.pb.buildURL("/_/logout"), { method: "POST", redirect: "manual" }).catch(() => {}); // out of both
            if (limited) out.then(() => open("#/login"));
        } else if (now && now != was) {
            if (isUser() || limited) setTimeout(() => open(location.search), 0); // another kind of account starts over
            else {
                followChoice().catch(() => {});
                menuForSuperuser();
            }
        }
        was = now;
    });

    const tryIt = (className) => {
        const link = document.createElement("a");
        link.href = app.pb.buildURL("/_/login");
        link.className = className;
        link.textContent = "Try the new Superdash!";
        link.addEventListener("click", async (e) => {
            if (!account()) return; // to its sign-in page
            e.preventDefault();
            if ((await ask("superdash").catch(() => ({}))).superdash) open("");
            else location.href = link.href;
        });
        return link;
    };

    document.addEventListener("mount:appHeader", (e) => {
        e.detail.querySelector(".app-header-separator").after(tryIt("header-link"));
    });
    document.addEventListener("mount:pageSuperuserLogin", (e) => {
        const link = tryIt("link-hint"), row = document.createElement("div");
        row.style.cssText = "margin-top: 20px; text-align: center";
        row.append(link);
        e.detail.append(row);
    });

    // PocketBase's sign-in page asks for a superuser. When other collections were let in, the same form takes their
    // accounts too: superusers are tried first, then each collection in order, as on Superdash's page.
    const signInForm = () => {
        const letIn = post({ ask: "sign-in" }).then((res) => res.json()).then((said) => said.signIn).catch(() => []);
        const collection = app.pb.collection;
        let methods; // what the page read about how superusers sign in
        let second = SUPERUSERS; // whose first of two steps is done

        // a user's token is refused by what PocketBase's dashboard loads next, and the page starts over anyway
        const quietly = async (signIn) => {
            const { loadCollections, loadSettings, loadOAuth2Providers } = app.store;
            Object.assign(app.store, { loadCollections() {}, loadSettings() {}, loadOAuth2Providers() {} });
            try {
                return await signIn();
            } catch (err) {
                Object.assign(app.store, { loadCollections, loadSettings, loadOAuth2Providers });
                throw err;
            }
        };

        const either = {
            async listAuthMethods(...args) {
                return (methods = await collection.call(app.pb, SUPERUSERS).listAuthMethods(...args));
            },
            async authWithPassword(...args) {
                let refused;
                for (const name of [SUPERUSERS, ...await letIn]) {
                    const signIn = () => collection.call(app.pb, name).authWithPassword(...args);
                    try {
                        return await (name == SUPERUSERS ? signIn() : quietly(signIn));
                    } catch (err) {
                        if (err.response?.mfaId) {
                            second = name;
                            if (methods.otp) methods.otp.enabled = true; // the page's second step
                            throw err;
                        }
                        refused ??= err;
                        if (err.status != 400 && err.status != 403) throw err;
                    }
                }
                throw refused;
            },
            requestOTP: (...args) => collection.call(app.pb, second).requestOTP(...args),
            authWithOTP(...args) {
                const signIn = () => collection.call(app.pb, second).authWithOTP(...args);
                return second == SUPERUSERS ? signIn() : quietly(signIn);
            },
            async requestPasswordReset(...args) {
                const names = [SUPERUSERS, ...await letIn];
                return (await Promise.all(names.map((name) => collection.call(app.pb, name).requestPasswordReset(...args))))[0];
            },
        };
        app.pb.collection = function(name) {
            return name == SUPERUSERS && !account() && /^#\/(login|request-password-reset)/.test(location.hash) ? either : collection.call(this, name);
        };

        document.addEventListener("mount:pageSuperuserLogin", async (e) => {
            second = SUPERUSERS;
            const names = await letIn;
            if (!names.length) return;
            app.store.title = "Sign in";
            for (const name of names) {
                const { oauth2 } = await collection.call(app.pb, name).listAuthMethods({ requestKey: null }).catch(() => ({}));
                if (!oauth2?.enabled || !oauth2.providers.length || !e.detail.isConnected) continue;
                e.detail.lastElementChild.before(t.div({ className: "flex gap-10 flex-wrap m-t-sm", style: "justify-content: center" }, oauth2.providers.map((p) =>
                    t.button({
                        type: "button",
                        className: "btn secondary",
                        onclick: () => quietly(() => collection.call(app.pb, name).authWithOAuth2({ provider: p.name })).catch((err) => app.checkApiError(err)),
                    }, t.span({ className: "txt" }, `Sign in with ${p.displayName || p.name}`)))));
            }
        });
    };

    // The app's own screens. pocketone.screen("#/posts/{id}", (route, here) => element) is a screen of the Superdash folder
    // posts, and that folder's +superdash.ts decides the rest: the server sends the menu that Superdash draws for the account
    // and the folders it may open. A tab of the menu is here when there's a screen at its address.
    const ours = (window.pocketone ||= {});
    const addresses = new Set(), folderOf = (address) => address.split(/[/?]/)[1];
    let said; // { menu, folders } from the server
    ours.screen = (address, draw) => {
        app.routes.superuserOnly(address, async (route) => {
            await menuForSuperuser();
            return draw(route, here());
        });
        addresses.add(address);
    };
    const items = () => said.menu
        .map((item) => ({ ...item, tabs: item.tabs.map((tab) => ({ label: tab.label, href: "#" + tab.href.slice(2).replace(/\/$/, "") })).filter((tab) => addresses.has(tab.href)) }))
        .filter((item) => item.tabs.length);

    // an icon as a class, which is what the header's links take
    const drawings = new CSSStyleSheet(), drawn = [];
    document.adoptedStyleSheets.push(drawings);
    const iconClass = (svg) => {
        if (!drawn.includes(svg)) {
            const mask = `url("data:image/svg+xml,${encodeURIComponent(svg)}") center / contain no-repeat`;
            drawings.insertRule(`.superdash-icon-${drawn.push(svg) - 1} { display: inline-block; width: 1.2em; height: 1.2em; background: currentColor; mask: ${mask}; }`);
        }
        return "superdash-icon-" + drawn.indexOf(svg);
    };
    const linkTo = ({ label, icon, tabs }) => ({ href: tabs[0].href, icon: iconClass(icon), label, isActive: () => tabs.some((tab) => app.utils.isActivePath(tab.href)) });

    // Where the open screen is in the menu: the item's name, and a sidebar with its tabs when it has more than one.
    const here = () => {
        const at = location.hash.split("?")[0], under = ({ href }) => at == href || at.startsWith(href + "/");
        const tab = items().flatMap((item) => item.tabs).filter(under).sort((a, b) => b.href.length - a.href.length)[0];
        const item = items().find((item) => item.tabs.some(({ href }) => href == tab?.href));
        return {
            label: item?.label ?? "",
            sidebar: () => item?.tabs.length > 1 ? app.components.pageSidebar({},
                t.nav({ className: "sidebar-content scrollable" },
                    t.details({ className: "nav-group", open: true },
                        t.summary({ tabIndex: -1, onfocusout: () => false, onclick: () => false, onkeyup: () => false }, item.label),
                        ...item.tabs.map(({ label, href }) => t.a({ href, className: `nav-item ${href == tab.href ? "active" : ""}` }, t.span({ className: "txt" }, label)))))) : null,
        };
    };

    // A superuser has the app's items after Collections, and everything of PocketBase's and the extensions' as it is.
    let asking;
    const menuForSuperuser = async () => {
        if (!account() || isUser() || !addresses.size) return;
        asking ??= (async () => {
            const res = await post({ ask: "menu" });
            if (!res.ok) throw new Error();
            said = await res.json();
            app.store.headerLinks.splice(1, 0, ...items().map(linkTo));
        })().catch(() => {
            asking = null;
            said ??= { menu: [], folders: [] };
            app.toasts.error("Could not load the app's menu.");
        });
        await asking;
    };
    watch(() => {
        if (app.store._ready) menuForSuperuser();
    });

    // For everyone but superusers. PocketBase's dashboard reads every collection and the settings, which the API gives only
    // superusers, so it gets what the server says to show instead. What's hidden here is for tidiness: the API decides
    // what an account may read and change.
    const limitedDashboard = () => {
        document.documentElement.classList.add("limited-account");
        document.head.append(t.link({ rel: "stylesheet", href: app.pb.buildURL("/_/extensions/superdash/limited.css") }));

        // the app's screens that Superdash's menu has for the account, or without any, Collections
        const collections = "#/collections", opening = "#/opening"; // where it waits for the answer
        app.routes.superuserOnly(opening, () => t.div({ className: "page" }, t.div({ className: "page-content txt-center" }, () => (app.store.isLoadingCollections ? t.span({ className: "loader lg" }) : null))));
        const { promise: ready, resolve: isReady } = Promise.withResolvers();
        const links = () => (items().length ? items().map(linkTo) : [{ href: collections, icon: "ri-database-2-line", label: "Collections" }]);
        const mayOpen = (address) => {
            const folder = folderOf(address);
            return folder == "collections" ? !items().length : said.folders.includes(folder) && [...addresses].some((a) => folderOf(a) == folder);
        };
        Object.assign(app.store, { headerLinks: [], settingsNavGroups: {} }); // until it's known
        let cleared;
        watch(() => {
            if (!app.store._ready || cleared) return; // the other extensions added theirs, which are for superusers
            cleared = true;
            Object.assign(app.store, { headerLinks: [], settingsNavGroups: {} });
            isReady();
        });
        const home = () => links()[0].href;

        // the header says who is signed in as Superdash's sidebar does, in the place of the email address
        const who = store({ name: account().email || "", type: "" });
        document.addEventListener("mount:appHeader", (e) => {
            e.detail.querySelector(".superuser-name").after(t.span({ className: "account-name txt-ellipsis", title: () => app.store.superuser?.email },
                () => who.name, () => (who.type ? t.small({}, who.type) : null)));
        });

        let loading;
        const load = () => (loading ??= followChoice()
            .then(async (answer) => {
                if (!answer) return; // on the way to Superdash
                Object.assign(who, { name: answer.account.name, type: answer.account.type });
                app.store.settings = answer.settings;
                app.store.collections = app.utils.sortedCollectionsByType(answer.collections);
                app.store.isLoadingCollections = false;
                await ready;
                const first = !said;
                said = answer;
                app.store.headerLinks = links();
                if (first) location.replace(["", "#/", opening].includes(asked) ? home() : asked);
                else stay();
            })
            .catch((err) => {
                app.store.isLoadingCollections = false;
                app.toasts.error(err.status ? err.message : "Could not load the dashboard.");
                if (err.status == 401 || err.status == 403) app.pb.authStore.clear();
            })
            .finally(() => (loading = null)));
        Object.assign(app.store, { loadCollections: load, silentlyReloadCollections: load, loadSettings() {}, loadOAuth2Providers() {} });
        // the token may have been refreshed before this file ran, and then PocketBase's own of these are under way or refused
        if (app.store.isLoadingCollections || app.store.isLoadingSettings || app.store.isLoadingOAuth2Providers) app.pb.cancelAllRequests();
        app.toasts.removeAll(false);
        Object.assign(app.store, { isLoadingSettings: false, isLoadingOAuth2Providers: false });
        app.store.isLoadingCollections = true;
        load();

        // the dashboard's other pages are for superusers, so they don't open
        const stay = (e) => {
            if (/^#\/(login|auth\/)/.test(location.hash) || (said ? mayOpen(location.hash) : location.hash == opening)) return;
            e?.stopImmediatePropagation(); // before the router, which starts later
            location.replace(said ? home() : opening);
        };
        window.addEventListener("hashchange", stay);
        stay();

        const rules = (c) => app.store.collections.find((x) => x.id == c?.id || x.name == c?.name)?.can || {};
        // no change allowed: show the record instead of a form
        const edit = app.modals.openRecordUpsert;
        app.modals.openRecordUpsert = (c, record, settings) =>
            record && !rules(c).update ? app.modals.openRecordPreview(record, settings) : edit(c, record, settings);
        watch(() => {
            const may = rules(app.store.activeCollection);
            for (const what of ["create", "delete"]) document.documentElement.classList.toggle("cannot-" + what, !may[what]);
        });
    };

    signInForm();
    if (limited) limitedDashboard();
    else followChoice().catch(() => {});

    // For the Roles screen too: whose accounts can sign in
    const API = "/api/_ext/superdash/access";
    ours.access = () => app.pb.send(API, { requestKey: null });

    // Settings > Extensions > Superdash: the switch that Superdash has on a collection's Sign-in tab
    (ours.settingsPages ||= {}).superdash = {
        title: "Superdash",
        draw() {
            const data = store({ loading: true, saving: false, on: [] });
            const load = () => ours.access().then((said) => (data.on = said.signIn)).catch((err) => app.checkApiError(err)).finally(() => (data.loading = false));
            const toggle = async (c, e) => {
                const on = e.target.checked;
                data.saving = true;
                try {
                    await app.pb.send(API, { method: "POST", body: { collection: c.id, on }, requestKey: null });
                    app.toasts.success(on ? `Accounts in ${c.name} can sign in.` : `Accounts in ${c.name} can't sign in any more.`);
                } catch (err) {
                    app.checkApiError(err);
                }
                await load();
                e.target.checked = data.on.includes(c.name);
                data.saving = false;
            };
            load();
            return t.div({ pbEvent: "superdashSettings" }, () => {
                if (data.loading) return t.div({ className: "block txt-center" }, t.span({ className: "loader" }));
                const accounts = app.store.collections.filter((c) => c.type == "auth" && c.name != SUPERUSERS);
                return t.div({},
                    t.h6({ className: "m-b-10" }, "Who can sign in"),
                    t.p({ className: "txt-hint" }, "Besides superusers, the accounts of the collections you turn on can sign in to both dashboards. They see the app's own pages that are opened to them. Here, when there are none, they see the collections that the API rules let them list."),
                    ...accounts.map((c) => t.div({ className: "field m-b-10" },
                        t.input({ id: `sign_in_${c.id}`, type: "checkbox", className: "switch", checked: () => data.on.includes(c.name), disabled: () => data.saving, onchange: (e) => toggle(c, e) }),
                        t.label({ htmlFor: `sign_in_${c.id}` }, c.name))),
                    accounts.length ? null : t.p({}, "This app has no collection of accounts. Add an auth collection first, such as staff."));
            });
        },
    };
}

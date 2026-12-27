// Fleet (PocketOne ext/fleet-map): the edges of a fleet on a map, live requests drawn over it, and the clicked edge's
// details beside it, at #/fleet-map. It reads edge.traffic/v1 with the superuser's own token. The map is the Leaflet that
// PocketBase's dashboard comes with (window.L). Served at /_/extensions/fleet-map/main.js.
(() => {
    const API = "/api/_c/edge.traffic/v1/";

    document.head.append(t.link({ rel: "stylesheet", href: app.pb.buildURL("/_/extensions/fleet-map/map.css") }));

    app.store.headerLinks.splice(Math.max(app.store.headerLinks.length - 1, 0), 0, { href: "#/fleet-map", icon: "ri-map-2-line", label: "Fleet" });

    // Where an edge's region is, by its code: the airport's (or the city's) three letters.
    const REGIONS = {
        ams: [52.31, 4.76], atl: [33.64, -84.43], blr: [13.2, 77.71], bom: [19.09, 72.87], cdg: [49.01, 2.55], del: [28.56, 77.1],
        dfw: [32.9, -97.04], ewr: [40.69, -74.17], fra: [50.04, 8.56], hnl: [21.32, -157.92], icn: [37.46, 126.44], itm: [34.79, 135.44],
        jnb: [-26.14, 28.25], lax: [33.94, -118.41], lhr: [51.47, -0.45], mad: [40.49, -3.57], man: [53.35, -2.28], mel: [-37.67, 144.84],
        mex: [19.44, -99.07], mia: [25.79, -80.29], nrt: [35.77, 140.39], ord: [41.98, -87.9], sao: [-23.43, -46.47], scl: [-33.39, -70.79],
        sea: [47.45, -122.31], sfo: [37.62, -122.38], sgp: [1.36, 103.99], sjc: [37.36, -121.93], sto: [59.65, 17.92], syd: [-33.95, 151.18],
    };
    // About the middle of each country, for the visitors' map.
    const COUNTRIES = {
        AR: [-38.4, -63.6], AT: [47.5, 14.5], AU: [-25.3, 133.8], BE: [50.5, 4.5], BR: [-14.2, -51.9], CA: [56.1, -106.3], CH: [46.8, 8.2],
        CL: [-35.7, -71.5], CN: [35.9, 104.2], CO: [4.6, -74.3], CZ: [49.8, 15.5], DE: [51.2, 10.4], DK: [56.3, 9.5], EG: [26.8, 30.8],
        ES: [40.5, -3.7], FI: [61.9, 25.7], FR: [46.2, 2.2], GB: [55.4, -3.4], GR: [39.1, 21.8], HK: [22.3, 114.2], ID: [-0.8, 113.9],
        IE: [53.4, -8.2], IL: [31.0, 34.8], IN: [20.6, 78.9], IR: [32.4, 53.7], IT: [41.9, 12.6], JP: [36.2, 138.3], KR: [35.9, 127.8],
        MX: [23.6, -102.5], MY: [4.2, 101.9], NG: [9.1, 8.7], NL: [52.1, 5.3], NO: [60.5, 8.5], NZ: [-40.9, 174.9], PH: [12.9, 121.8],
        PL: [51.9, 19.1], PT: [39.4, -8.0], RO: [45.9, 24.9], RU: [61.5, 105.3], SA: [23.9, 45.1], SE: [60.1, 18.6], SG: [1.35, 103.8],
        TH: [15.9, 100.9], TR: [38.9, 35.2], TW: [23.7, 121.0], UA: [48.4, 31.2], US: [39.8, -98.5], VN: [14.1, 108.3], ZA: [-30.6, 22.9],
    };

    const some = (n, one) => `${n.toLocaleString()} ${one}${n === 1 ? "" : "s"}`;
    const small = (...text) => t.span({ className: "txt-hint txt-sm" }, ...text);
    const ago = (ms) => {
        const s = Math.max(0, Math.round(ms / 1000));
        if (s === Infinity) return "never";
        if (s < 5) return "just now";
        if (s < 120) return `${s} seconds ago`;
        if (s < 7200) return `${Math.round(s / 60)} minutes ago`;
        if (s < 172800) return `${Math.round(s / 3600)} hours ago`;
        return `${Math.round(s / 86400)} days ago`;
    };

    function worldMap(box, options) {
        const map = L.map(box, { worldCopyJump: true, ...options });
        L.tileLayer("https://tile.openstreetmap.org/{z}/{x}/{y}.png", {
            maxZoom: 19,
            referrerPolicy: "origin", // their rules ask for a Referer: the dashboard's address, not the page's
            attribution: "&copy; <a href=\"https://www.openstreetmap.org/copyright\" target=\"_blank\" rel=\"noopener noreferrer\">OpenStreetMap</a>",
        }).addTo(map);
        return map;
    }

    const LATE = 30000, GONE = 60000; // without a heartbeat; edges send one every 10 to 15 seconds
    const RISE = 2400, FADE = 30000; // how long a country takes to grow into view and to fade out
    const MOST = 600; // moving points at once; more are left out
    const SHOWN = 48; // how many reports the graph shows
    const STATES = { ok: "online", risk: "late or draining", down: "offline" };
    const LABELS = { online: "success", draining: "warning", late: "warning", offline: "danger" };

    // fleetMap draws what it's given into its element. page() gives it the edges, their counts and the requests.
    function fleetMap() {
        const tiles = t.div({ className: "fleet-tiles" });
        const canvas = t.canvas({ className: "fleet-shots" });
        const legend = t.div({ className: "fleet-legend" }, "Loading the edges…");
        const heatBox = t.div({ className: "fleet-tiles fleet-heat" });
        const spark = t.span({ className: "fleet-spark" });
        const visitors = t.p({ className: "fleet-countries" });
        const part = { name: t.h6({}), region: small(), status: t.span({}), seen: t.p({ className: "txt-hint" }), window: small(), requests: t.strong({}), errors: t.strong({}) };
        const lists = { hosts: t.tbody({}), ips: t.tbody({}) };
        const busiest = (title, body) => t.table({}, t.thead({}, t.tr({}, t.th({}, title), t.th({ className: "min-width txt-right" }, "Requests"))), body);

        const side = t.aside({ className: "fleet-side", ariaLabel: "Edge", inert: true },
            t.div({ className: "fleet-edge" },
                t.div({ className: "flex gap-10" },
                    t.div({ className: "fleet-name" }, part.name, part.region),
                    part.status,
                    t.button({ type: "button", className: "btn sm circle transparent secondary", ariaLabel: app.attrs.tooltip("Close"), onclick: () => select("") },
                        t.i({ className: "ri-close-line", ariaHidden: true }))),
                part.seen,
                t.p({}, t.strong({}, "Requests "), part.window),
                t.p({ className: "fleet-traffic" }, part.requests, part.errors),
                spark,
                t.p({}, t.strong({}, "Where the visitors are")),
                heatBox,
                visitors,
                busiest("Busiest hosts", lists.hosts),
                busiest("Busiest IP addresses", lists.ips)));
        const root = t.div({ className: "fleet-map" }, t.div({ className: "fleet-view" }, tiles, canvas, legend), side);

        // ---- the fleet ----

        // An edge's status is what it said last, so one that died without a word still says online: its silence decides.
        const silent = (edge) => performance.now() - edge.beatAt;
        const statusOf = (edge) => {
            if (edge.record.status === "offline" || silent(edge) > GONE) return "offline";
            if (edge.record.status === "draining") return "draining";
            return edge.record.status === "stale" || silent(edge) > LATE ? "late" : "online";
        };
        const stateOf = (edge) => ({ online: "ok", offline: "down" })[statusOf(edge)] || "risk";
        const placeOf = ({ record }) => REGIONS[(record.region || "").toLowerCase()]; // [lat, lon], or undefined

        // By name: { record, beatAt, counts, requests, errors }. beatAt is the last heartbeat by performance.now(), and
        // -Infinity when there was none. requests and errors are for the graph.
        const edges = new Map();
        const dots = new Map();
        let fleet, resized, loaded = false, fitted = false, selected = "";

        function drawDots() {
            for (const [id, dot] of dots) {
                if (edges.has(id)) continue;
                dot.remove();
                dots.delete(id);
            }
            for (const [id, edge] of edges) {
                const at = placeOf(edge);
                if (!at) continue;
                let dot = dots.get(id);
                if (!dot) {
                    dot = L.circleMarker(at, { weight: 2, fillOpacity: 0.95 }).addTo(fleet);
                    dot.bindTooltip(t.span({}), { direction: "top", offset: [0, -6] });
                    const toggle = () => select(selected === id ? "" : id);
                    dot.on("click", (e) => {
                        L.DomEvent.stopPropagation(e); // not also a click on the map, which closes the details
                        toggle();
                    });
                    const path = dot.getElement();
                    path.setAttribute("tabindex", "0");
                    path.setAttribute("role", "button");
                    path.addEventListener("keydown", (e) => {
                        if (e.key !== "Enter" && e.key !== " ") return;
                        e.preventDefault();
                        toggle();
                    });
                    dots.set(id, dot);
                }
                const state = stateOf(edge);
                dot.setLatLng(at).setRadius(id === selected || state !== "ok" ? 9 : 7);
                const path = dot.getElement();
                path.setAttribute("class", `leaflet-interactive fleet-dot ${state}${id === selected ? " selected" : ""}`);
                path.setAttribute("aria-label", `${id}, ${statusOf(edge)}`);
                dot.setTooltipContent(t.span({}, t.strong({}, id), ` in ${edge.record.region}`, t.br({}), `Last heartbeat: ${ago(silent(edge))}`));
                // moving a dot takes the focus from it
                if ((state !== "ok" || id === selected) && document.activeElement !== path) dot.bringToFront();
            }
            if (!fitted && dots.size) {
                fleet.fitBounds(L.featureGroup([...dots.values()]).getBounds(), { padding: [24, 24], maxZoom: 5 });
                fitted = true;
            }
        }

        function drawLegend(requests) {
            if (!edges.size) {
                legend.textContent = loaded ? "The fleet has no edges yet." : "Loading the edges…";
                return;
            }
            const dot = (state) => t.i({ className: `fleet-dot ${state}` });
            const all = [...edges.values()];
            const lines = [t.div({ className: "fleet-counts" }, ...Object.entries(STATES).map(([state, says]) =>
                t.span({}, dot(state), `${all.filter((e) => stateOf(e) === state).length} ${says}`)))];
            const wrong = all.filter((e) => stateOf(e) !== "ok");
            if (wrong.length) {
                lines.push(t.div({ className: "fleet-counts" }, ...wrong.map((e) => t.span({}, dot(stateOf(e)), t.strong({}, e.record.name),
                    silent(e) === Infinity ? ": no heartbeat yet" : `: ${statusOf(e)}, last heartbeat ${ago(silent(e))}`))));
            }
            const lost = all.filter((e) => !placeOf(e)).map((e) => e.record.name);
            if (lost.length) lines.push(t.div({}, `The map doesn't know the region of: ${lost.join(", ")}.`));
            if (requests) lines.push(t.div({}, requests));
            if (!selected) lines.push(small("Click an edge to see its details."));
            legend.replaceChildren(...lines);
        }

        // ---- one edge's details ----

        // Countries grow into view and fade out, so the picture doesn't jump with every report.
        const heats = new Map(); // by edge: { at, spots: { country: { shown, target } } }
        const views = new Map(); // by edge: where its map was left
        const spots = new Map();
        let heat, heatFrame = 0, heatDrawn = 0;

        function age(id) {
            const h = heats.get(id), now = performance.now(), dt = now - h.at;
            h.at = now;
            for (const [code, s] of Object.entries(h.spots)) {
                s.shown += (s.target - s.shown) * Math.min(1, dt / (s.target ? RISE : FADE));
                if (!s.target && s.shown < 0.08) delete h.spots[code];
            }
            return h.spots;
        }

        function warm(id, counts) {
            if (!heats.has(id)) heats.set(id, { at: performance.now(), spots: {} });
            const now = age(id);
            for (const s of Object.values(now)) s.target = 0;
            for (const { value, requests } of counts || []) (now[value] ||= { shown: 0 }).target = requests;
        }

        const flag = (code) => String.fromCodePoint(...[...code].map((c) => 0x1f1e6 - 65 + c.charCodeAt(0)));

        function drawHeat(now = performance.now()) {
            heatFrame = selected ? requestAnimationFrame(drawHeat) : 0;
            if (!heatFrame || now - heatDrawn < 48) return;
            heatDrawn = now;
            const rows = Object.entries(heats.has(selected) ? age(selected) : {}).map(([code, s]) => [code, s.shown]).filter(([, n]) => n > 0.08).sort((a, b) => b[1] - a[1]);
            const seen = new Set();
            for (const [code, count] of rows.slice(0, 24)) {
                if (!COUNTRIES[code]) continue;
                seen.add(code);
                const strength = count / rows[0][1], radius = 5 + strength * 16, opacity = 0.18 + strength * 0.62;
                let spot = spots.get(code);
                if (!spot) {
                    const bloom = L.circleMarker(COUNTRIES[code], { weight: 0, interactive: false }).addTo(heat);
                    const core = L.circleMarker(COUNTRIES[code], { weight: 1.2 }).bindTooltip("", { direction: "top", sticky: true }).addTo(heat);
                    spots.set(code, (spot = { bloom, core }));
                }
                spot.bloom.setRadius(radius * 1.65).setStyle({ fillOpacity: opacity * 0.28 });
                spot.core.setRadius(radius).setStyle({ fillOpacity: opacity }).setTooltipContent(`${code}: about ${Math.round(count)} requests`);
                for (const m of [spot.bloom, spot.core]) {
                    m.getElement().classList.add("fleet-hot");
                    m.getElement().classList.toggle("most", strength >= 0.82);
                }
            }
            for (const [code, spot] of spots) {
                if (seen.has(code)) continue;
                spot.bloom.remove();
                spot.core.remove();
                spots.delete(code);
            }
            const top = rows.slice(0, 4).map(([code, count]) => [code, String(Math.round(count))]);
            if (visitors.dataset.shown === JSON.stringify(top)) return;
            visitors.dataset.shown = JSON.stringify(top);
            visitors.replaceChildren(...(top.length ? top.map(([code, count]) => t.span({}, `${/^[A-Z]{2}$/.test(code) ? flag(code) + " " : ""}${code} `, t.strong({}, count))) : [small("No countries known.")]));
        }

        function openHeat() {
            if (!heat) {
                heat = worldMap(heatBox, { minZoom: 1, maxZoom: 18, center: [20, 0], zoom: 1 });
                heat.on("moveend", () => selected && views.set(selected, [heat.getCenter(), heat.getZoom()]));
            }
            heat.invalidateSize(false);
            heat.setView(...(views.get(selected) || [[20, 0], 1]), { animate: false });
            if (!heatFrame) drawHeat();
        }

        const svg = (name, attrs, ...children) => {
            const e = document.createElementNS("http://www.w3.org/2000/svg", name);
            for (const [k, v] of Object.entries(attrs)) e.setAttribute(k, v);
            e.append(...children);
            return e;
        };

        // drawSpark draws the last reports' requests and errors, as two lines
        function drawSpark({ requests, errors }) {
            if (!requests.length) {
                spark.replaceChildren();
                return;
            }
            const width = 100, height = 40, most = Math.max(...requests, 1);
            const line = (values) => (values.length > 1 ? values : [values[0], values[0]])
                .map((v, i, all) => `${((i / (all.length - 1)) * width).toFixed(2)},${(height - 2 - (v / most) * (height - 4)).toFixed(2)}`).join(" ");
            spark.replaceChildren(svg("svg", { viewBox: `0 0 ${width} ${height}`, preserveAspectRatio: "none", "aria-hidden": "true" },
                svg("polyline", { points: line(requests) }), svg("polyline", { points: line(errors), class: "errors" })));
        }

        function drawDetails() {
            const edge = edges.get(selected);
            const { record, counts } = edge, errors = counts?.errors || 0, status = statusOf(edge);
            part.name.textContent = record.name;
            part.region.textContent = record.region || "No region";
            part.status.textContent = status;
            part.status.className = `label ${LABELS[status]}`;
            part.seen.textContent = `Last heartbeat: ${ago(silent(edge))}.`;
            part.window.textContent = counts ? `in ${some(Math.max(1, Math.round((Date.parse(counts.until) - Date.parse(counts.since)) / 1000)), "second")}` : "";
            part.requests.textContent = counts ? some(counts.requests, "request") : "No report yet";
            part.errors.textContent = counts ? some(errors, "error") : "";
            part.errors.className = errors ? "txt-danger" : "txt-hint";
            drawSpark(edge);
            for (const [name, body] of Object.entries(lists)) {
                const rows = (counts?.[name] || []).map(({ value, requests }) => t.tr({}, t.td({}, value), t.td({ className: "min-width txt-right" }, requests.toLocaleString())));
                body.replaceChildren(...(rows.length ? rows : [t.tr({}, t.td({ colSpan: 2, className: "txt-hint" }, "None."))]));
            }
        }

        function select(id) {
            if (id === selected) return;
            selected = id;
            root.classList.toggle("open", !!id);
            side.inert = !id;
            if (id) {
                for (const { bloom, core } of spots.values()) {
                    bloom.remove();
                    core.remove();
                }
                spots.clear();
                drawDetails();
                openHeat();
                if (side.offsetTop > root.offsetTop + 1) side.scrollIntoView({ behavior: "smooth" }); // on a phone it's below the map
            }
            drawDots();
        }

        // ---- live requests ----

        // The edges send a sample of the requests that entered them, once a second. A request that another edge served is a
        // round trip: a blue point goes there, and one in the answer's color comes back. One that the edge served itself is a
        // ring.
        const shots = [];
        let shotFrame = 0;

        // the dashboard's colors, as the canvas takes them; read again now and then, since its light and dark differ
        let colors = {};
        function readColors() {
            const probe = t.i({ hidden: true });
            root.append(probe);
            for (const name of ["info", "success", "warning", "danger"]) {
                probe.style.color = `var(--${name}Color)`;
                colors[name] = getComputedStyle(probe).color;
            }
            probe.remove();
        }
        const colorOf = (status) => (status >= 500 ? "danger" : status >= 400 ? "warning" : "success");

        function shoot(name, requests) {
            const from = edges.has(name) && placeOf(edges.get(name));
            if (!from || document.hidden) return;
            const now = performance.now();
            for (const { served_by, status } of requests) {
                if (shots.length >= MOST) break;
                const to = served_by !== name && edges.has(served_by) ? placeOf(edges.get(served_by)) : undefined;
                shots.push({
                    from, to, color: colorOf(status),
                    start: now + Math.random() * 950, // a sample is about a second of requests, spread over the next one
                    lasts: to ? 1400 + Math.min(1400, Math.hypot(to[0] - from[0], to[1] - from[1]) * 10) : 900,
                });
            }
            shotFrame ||= requestAnimationFrame(drawShots);
        }

        // The way from a to b bends to one side by a fifth of its length.
        function along(a, b, p) {
            const u = 1 - p, cx = (a.x + b.x) / 2 - (b.y - a.y) * 0.2, cy = (a.y + b.y) / 2 + (b.x - a.x) * 0.2;
            return [u * u * a.x + 2 * u * p * cx + p * p * b.x, u * u * a.y + 2 * u * p * cy + p * p * b.y];
        }

        function drawShots(now) {
            const { clientWidth: w, clientHeight: h } = canvas, dpr = devicePixelRatio || 1;
            if (canvas.width !== Math.round(w * dpr) || canvas.height !== Math.round(h * dpr)) {
                canvas.width = Math.round(w * dpr);
                canvas.height = Math.round(h * dpr);
            }
            const g = canvas.getContext("2d");
            g.setTransform(dpr, 0, 0, dpr, 0, 0);
            g.clearRect(0, 0, w, h);
            for (let i = shots.length - 1; i >= 0; i--) if (now - shots[i].start > shots[i].lasts) shots.splice(i, 1);
            for (const s of shots) {
                const at = (now - s.start) / s.lasts;
                if (at < 0) continue;
                const a = fleet.latLngToContainerPoint(s.from);
                if (!s.to) {
                    g.beginPath();
                    g.arc(a.x, a.y, 6 + at * 16, 0, Math.PI * 2);
                    g.globalAlpha = (1 - at) * 0.8;
                    g.strokeStyle = colors[s.color];
                    g.lineWidth = 2;
                    g.stroke();
                    continue;
                }
                const b = fleet.latLngToContainerPoint(s.to), back = at >= 0.5, leg = back ? at * 2 - 1 : at * 2;
                g.fillStyle = colors[back ? s.color : "info"];
                for (let k = 6; k >= 0; k--) { // the tail, then the point
                    const p = leg - k * 0.07;
                    if (p < 0) continue;
                    g.beginPath();
                    g.arc(...along(a, b, back ? 1 - p : p), k ? 2.2 - k * 0.2 : 3.2, 0, Math.PI * 2);
                    g.globalAlpha = k ? (1 - k / 7) * 0.5 : 1;
                    g.fill();
                }
            }
            g.globalAlpha = 1;
            shotFrame = shots.length ? requestAnimationFrame(drawShots) : 0;
        }

        return {
            root,
            // open starts the map, once its element is in the page
            open() {
                readColors();
                fleet = worldMap(tiles, { center: [25, 10], zoom: 2, minZoom: 1, maxZoom: 10 });
                fleet.on("click", () => select(""));
                // The map gets narrower or wider while the details slide: Leaflet has to measure it again, and the clicked
                // edge has to stay in view.
                resized = new ResizeObserver(() => {
                    fleet.invalidateSize({ pan: false });
                    const at = selected && placeOf(edges.get(selected));
                    if (at) fleet.panInside(at, { padding: [60, 60], animate: false });
                });
                resized.observe(tiles);
            },
            close() {
                resized.disconnect();
                cancelAnimationFrame(heatFrame);
                cancelAnimationFrame(shotFrame);
                heat?.remove();
                fleet.remove();
            },
            // list takes the fleet's edges, as edge.traffic/v1 lists them, at the app's time `at`
            list({ edges: list, at }) {
                loaded = true;
                for (const name of [...edges.keys()]) {
                    if (list.some((e) => e.name === name)) continue;
                    if (selected === name) select("");
                    edges.delete(name);
                    heats.delete(name);
                }
                for (const record of list) {
                    const beatAt = record.last_seen ? performance.now() - (Date.parse(at) - Date.parse(record.last_seen)) : -Infinity;
                    const edge = edges.get(record.name);
                    if (edge) Object.assign(edge, { record, beatAt });
                    else edges.set(record.name, { record, beatAt, requests: [], errors: [] });
                }
            },
            // counts takes one edge's report
            counts(counts) {
                const edge = edges.get(counts.edge);
                if (!edge || edge.counts?.until === counts.until) return; // not listed yet, or the stream opened again
                edge.counts = counts;
                for (const key of ["requests", "errors"]) if (edge[key].push(counts[key]) > SHOWN) edge[key].shift();
                warm(counts.edge, counts.countries);
            },
            shoot, // requests that entered at the edge called name
            // draw draws what changed. requests is the legend's line about them
            draw(requests) {
                readColors();
                drawDots();
                drawLegend(requests);
                if (selected) drawDetails();
            },
        };
    }

    // The page
    // ---------------------------------------------------------------

    app.routes.superuserOnly("#/fleet-map", () => {
        app.store.title = "Fleet";
        const map = fleetMap();
        const problem = t.div({ className: "alert danger m-b-sm", role: "alert", hidden: true });
        const wrong = (text) => {
            problem.textContent = text;
            problem.hidden = !text;
        };

        async function api(path, signal) {
            const res = await fetch(app.pb.buildURL(API + path), { headers: { Authorization: app.pb.authStore.token }, signal });
            if (res.ok) return res;
            const { message } = await res.json().catch(() => ({}));
            throw Object.assign(new Error(message || `The app refused a request (${res.status}).`), { status: res.status });
        }

        const samples = []; // { at, total, drawn }, of the last 5 seconds
        let live = false;
        function rate() {
            while (samples.length && performance.now() - samples[0].at > 5000) samples.shift();
            if (!live) return "";
            if (!samples.length) return "Waiting for the edges to send live requests…";
            const each = (key) => {
                const n = samples.reduce((sum, s) => sum + s[key], 0) / 5;
                return n >= 10 ? Math.round(n).toLocaleString() : n.toFixed(1);
            };
            return `Live requests: ${each("total")} a second in the whole fleet, ${each("drawn")} of them drawn.`;
        }

        function heard(event) {
            for (const counts of event.edges || []) map.counts(counts);
            if (event.counts) map.counts(event.counts);
            if (event.sample) {
                const { edge, total, requests = [] } = event.sample;
                samples.push({ at: performance.now(), total, drawn: requests.length });
                map.shoot(edge, requests);
            }
        }

        async function follow(signal) {
            const res = await api("stream", signal);
            const reader = res.body.pipeThrough(new TextDecoderStream()).getReader();
            live = true;
            for (let rest = ""; ;) {
                const { value, done } = await reader.read();
                if (done) return;
                const events = (rest + value).split("\n\n");
                rest = events.pop();
                for (const text of events) {
                    const data = /^data: ?(.*)$/m.exec(text)?.[1];
                    if (!data) continue;
                    if (/^event: ?error$/m.test(text)) throw new Error(JSON.parse(data).message);
                    heard(JSON.parse(data));
                }
            }
        }

        // Following the stream is what makes every edge send samples, so a tab in the background doesn't.
        const loadEdges = async (signal) => {
            const list = await (await api("edges", signal)).json();
            if (!signal.aborted) map.list(list);
        };
        let stop, drawing;
        async function run() {
            const { signal } = (stop = new AbortController());
            const refresh = setInterval(() => loadEdges(signal).catch(() => {}), 10000); // the stream says what's wrong
            for (let retry = 0; !signal.aborted; retry++) {
                const since = Date.now();
                try {
                    await loadEdges(signal);
                    wrong("");
                    await follow(signal);
                } catch (err) {
                    if (signal.aborted) break;
                    if (err.status === 401) {
                        app.checkApiError(err);
                        break;
                    }
                    wrong(`${err instanceof TypeError ? "The app doesn't answer." : err.message} Trying again…`);
                }
                if (signal.aborted) break;
                live = false;
                if (Date.now() - since > 30000) retry = 0;
                await new Promise((next) => setTimeout(next, Math.min(30000, 1000 * 2 ** retry)));
            }
            clearInterval(refresh);
        }
        function shownOrHidden() {
            stop?.abort();
            live = false;
            if (!document.hidden) run();
        }

        return t.div(
            {
                pbEvent: "fleetMapPage",
                className: "page page-fleet-map",
                onmount: () => {
                    map.open();
                    document.addEventListener("visibilitychange", shownOrHidden);
                    drawing = setInterval(() => map.draw(rate()), 1000);
                    shownOrHidden();
                },
                onunmount: () => {
                    document.removeEventListener("visibilitychange", shownOrHidden);
                    clearInterval(drawing);
                    stop?.abort();
                    map.close();
                },
            },
            t.div({ className: "page-content full-height" },
                t.header({ className: "page-header" }, t.nav({ className: "breadcrumbs" }, t.div({ className: "breadcrumb-item" }, "Fleet"))),
                problem,
                map.root,
                t.p({ className: "txt-hint txt-sm" },
                    "Each dot is an edge. A moving point is a live request: blue on its way to the edge that serves it, then green on its way back, or orange for a 4xx answer and red for a 5xx. A ring is a request that the edge served itself."),
                t.footer({ className: "page-footer" }, app.components.credits())));
    });
})();

// Settings → Extensions → Mail Relay (PocketOne ext/mailrelay): where this app's mail goes and the host's limits. There's
// nothing to set, so the page is drawn here instead of by settings/v1's form. Served at /_/extensions/mailrelay/main.js.
{
    const draw = () => {
        const data = store({ loading: true, status: null });
        async function load() {
            data.loading = true;
            try {
                data.status = (await app.pb.send("/api/_c/settings/v1/get?extension=mailrelay", { requestKey: null })).values;
            } catch (err) {
                app.checkApiError(err);
            }
            data.loading = false;
        }
        load();

        const mailSettings = () => t.a({ href: "#/settings/mail" }, "Mail settings");
        const row = (name, value) => t.tr(null, t.th({ className: "min-width" }, name), t.td(null, value));
        return t.div(null, () => {
            const s = data.status;
            if (!s) return data.loading ? t.div({ className: "block txt-center" }, t.span({ className: "loader" })) : null;
            if (!s.send) {
                return t.div({ className: "alert warning" },
                    "The host doesn't send mail for this app. It goes only through the app's own SMTP server, which you set in ", mailSettings(), ".");
            }
            return [
                s.active
                    ? t.p(null, "SMTP is off, so the host sends this app's mail as ", t.strong(null, s.address), ". To send it yourself, turn on SMTP in ", mailSettings(), ".")
                    : t.p(null, "This app's mail goes through its own SMTP server. With SMTP off in ", mailSettings(), ", the host sends it as ", t.strong(null, s.address), "."),
                t.table({ className: "responsive-table m-b-base" }, t.tbody(null,
                    row("Sent by the host today", `${s.sentToday} of ${s.daily}`),
                    row("Messages a minute", `up to ${s.perMinute}`))),
                t.p({ className: "txt-hint" }, "A message counts once, whatever its number of recipients. The day starts at midnight UTC. Past a limit, mail is refused. Only the host can change the limits."),
            ];
        });
    };
    ((window.pocketone ||= {}).settingsPages ||= {}).mailrelay = { title: "Mail Relay", draw };
}

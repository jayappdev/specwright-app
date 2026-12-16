// Home › Pinned: tiles and pages pinned from dashboards, live (read again
// whenever a flow's run starts or ends, as an open dashboard is), with the
// same notes, soft messages and alert badges.
import { useEffect, useState } from "react";
import { backend } from "../../api/backend.js";
import { S, toast, errMsg } from "../../store.js";
import { Tile } from "./Tiles.jsx";

const openBoard = (id, page) => import("../Dashboards.jsx").then((m) => m.showDashboard(id, page));

export function Pinned() {
  const [pins, setPins] = useState(null);
  const load = () =>
    backend
      .DashboardPins()
      .then((p) => setPins(p || []))
      .catch(() => setPins([]));
  useEffect(() => {
    load();
  }, [S.dashTick, S.ws?.root]);
  if (!pins?.length) return null;
  const unpin = async (p) => {
    try {
      await backend.UnpinDashboard(p.pin);
      load();
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  return (
    <section className="home-sec home-pins mx-palette" aria-label="Pinned from dashboards">
      <div className="home-sec-head">
        <h2>Pinned</h2>
      </div>
      <div className="home-pin-grid">
        {pins.map((p) => {
          const key = p.pin.dashboard + "/" + p.pin.page + "/" + (p.pin.tile || "");
          const where = (
            <div className="home-pin-where">
              <button className="link" onClick={() => openBoard(p.pin.dashboard, p.pin.page)}>
                {p.dashboardName}
                {p.pageTitle ? " › " + p.pageTitle : ""}
              </button>
              <button
                className="link muted"
                onClick={() => unpin(p)}
                aria-label={"Unpin " + (p.tile?.title || p.pageTitle)}
              >
                Unpin
              </button>
            </div>
          );
          if (p.missing)
            return (
              <div key={key} className="db-tile home-pin-page">
                <p className="muted">This tile or page is not on the dashboard any more.</p>
                {where}
              </div>
            );
          if (p.tile)
            return (
              <div
                key={key}
                className="home-pin"
                style={{ "--w": Math.min(p.tile.w || 4, 6), "--h": p.tile.h || 2 }}
              >
                <Tile t={{ ...p.tile, w: Math.min(p.tile.w || 4, 6) }} dashId={p.pin.dashboard} />
                {where}
              </div>
            );
          return (
            <div key={key} className="db-tile home-pin-page">
              <h3>{p.pageTitle}</h3>
              <p className="muted">
                {p.tiles} tile{p.tiles === 1 ? "" : "s"}
                {p.alerts ? ` · ${p.alerts} alert${p.alerts === 1 ? "" : "s"} firing` : ""}
                {p.summary ? " · " + p.summary : ""}
              </p>
              <button className="btn secondary" onClick={() => openBoard(p.pin.dashboard, p.pin.page)}>
                Open the page
              </button>
              {where}
            </div>
          );
        })}
      </div>
    </section>
  );
}

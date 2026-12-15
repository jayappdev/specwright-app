// ChatSkills: skills (Library › Skills) added to one chat session, on top
// of the Chatflow's own (Flow designer › Skills). Each is read first or on
// demand, at its current version or a saved one (core SetChatSkills,
// skilluse.go); a skill added mid-conversation is announced to the AI with
// the next message.
import { useEffect, useRef, useState } from "react";
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon } from "../ui.jsx";
import { SkillPicker } from "./SkillPicker.jsx";

export function ChatSkills({ s, flowSkills = [], onChange }) {
  const [open, setOpen] = useState(false);
  const wrap = useRef(null);
  useEffect(() => {
    if (!open) return;
    const off = (e) => !wrap.current?.contains(e.target) && setOpen(false);
    document.addEventListener("mousedown", off);
    return () => document.removeEventListener("mousedown", off);
  }, [open]);
  const on = s.skills || [];
  const set = async (skills) => {
    try {
      onChange(await backend.SetChatSkills(s.flow, s.id, skills));
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  return (
    <div className="chat-conn" ref={wrap}>
      <button
        className={"btn secondary btn-sm" + (on.length ? " is-on" : "")}
        aria-haspopup="menu"
        aria-expanded={open}
        title={
          on.length
            ? "Skills added to this conversation: " + on.map((x) => x.name || x.path).join(", ")
            : "Add a skill: instructions the AI follows in this conversation"
        }
        onClick={() => setOpen(!open)}
      >
        <Icon.spark /> {on.length ? `Skills · ${on.length}` : "Skills"}
      </button>
      {open && (
        <div className="chat-conn-menu chat-skill-menu" role="menu" aria-label="Skills">
          <small className="muted">
            Added to this conversation only. Always: the AI reads it first. On demand: it reads it when a
            question needs it.
            {flowSkills.length > 0 &&
              " The Chatflow's own skills apply too: " +
                flowSkills.map((x) => x.name || x.path).join(", ") +
                "."}
          </small>
          <SkillPicker value={on} onChange={set} />
          <button
            className="link"
            onClick={() => {
              setOpen(false);
              S.view = "skills";
              update();
            }}
          >
            Manage skills…
          </button>
        </div>
      )}
    </div>
  );
}

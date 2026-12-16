// Closable: a box on a page (a banner) with a Close button that folds it to
// one line, its summary and Show. Folding rather than removing keeps what
// the box offers (a trial's Apply, a failure's reason) one click away. Which
// boxes are folded is kept for the session, by id.
import { S, update } from "../store.js";
import { Icon } from "../ui.jsx";

const folded = () => (S.folded ||= {});

export function Closable({ id, summary, error = false, children }) {
  if (folded()[id])
    return (
      <div className={"banner closable-folded" + (error ? " error" : "")}>
        <span>{summary}</span>
        <button
          className="link"
          onClick={() => {
            delete folded()[id];
            update();
          }}
        >
          Show
        </button>
      </div>
    );
  return (
    <div className="closable">
      {children}
      <button
        className="icon-btn closable-x"
        aria-label="Close"
        title="Close: fold to one line"
        onClick={() => {
          folded()[id] = true;
          update();
        }}
      >
        <Icon.x />
      </button>
    </div>
  );
}

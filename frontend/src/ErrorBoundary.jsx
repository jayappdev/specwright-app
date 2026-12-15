// ErrorBoundary keeps one failing part of the app from taking down the
// rest: without it, an error while rendering (say, a file the preview could
// not handle) unmounts the whole React tree and leaves an empty window. The
// part that failed shows what went wrong, with Try again (and, for a panel
// or a floating box, Close); the rest of the app keeps working.
import { Component } from "react";
import { Icon } from "./ui.jsx";

export class ErrorBoundary extends Component {
  constructor(props) {
    super(props);
    // closed: the message of an error you closed; while the same error
    // comes back it stays closed (a floating box sits over the window's
    // buttons, and Try again would only show it again)
    this.state = { error: null, closed: "" };
  }
  static getDerivedStateFromError(error) {
    return { error };
  }
  componentDidCatch(error, info) {
    console.error(`[${this.props.name || "app"}] ${error?.message || error}`, info?.componentStack || "");
  }
  componentDidUpdate(prev) {
    // a new view (or file) gets a fresh start
    if (prev.resetKey !== this.props.resetKey && (this.state.error || this.state.closed))
      this.setState({ error: null, closed: "" });
  }
  render() {
    const { error, closed } = this.state;
    if (!error) return this.props.children;
    const { name = "This part of the app", onClose, full, floating } = this.props;
    const msg = String(error?.message || error);
    if (floating && closed === msg) return null;
    // a floating box can always be closed; a panel also closes itself
    const close =
      onClose || floating
        ? () => {
            this.setState({ error: null, closed: floating ? msg : "" });
            onClose?.();
          }
        : null;
    return (
      <div
        className={"card err-boundary" + (full ? " full" : "") + (floating ? " floating" : "")}
        role="alert"
      >
        {close && (
          <button className="icon-btn err-boundary-x" aria-label="Close" title="Close" onClick={close}>
            <Icon.x />
          </button>
        )}
        <h3>{name} ran into a problem</h3>
        <p className="wf-desc">
          The rest of the app still works.{" "}
          {close ? "Close this, or try again." : "Try again, or switch to another view."}
        </p>
        <pre className="code err-boundary-msg">{msg}</pre>
        <div className="row-actions">
          <button className="btn primary" onClick={() => this.setState({ error: null })}>
            Try again
          </button>
          {close && (
            <button className="btn secondary" onClick={close}>
              Close
            </button>
          )}
          {full && (
            <button className="btn secondary" onClick={() => window.location.reload()}>
              Reload the app
            </button>
          )}
        </div>
      </div>
    );
  }
}

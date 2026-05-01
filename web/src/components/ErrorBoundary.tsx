import { Component, type ErrorInfo, type ReactNode } from "react";

type FallbackRender = ReactNode | ((error: Error, reset: () => void) => ReactNode);

type Props = {
  fallback?: FallbackRender;
  onError?: (error: Error, info: ErrorInfo) => void;
  children: ReactNode;
};

type State = {
  error: Error | null;
};

export class ErrorBoundary extends Component<Props, State> {
  state: State = { error: null };

  static getDerivedStateFromError(error: Error): State {
    return { error };
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    const meta = import.meta as ImportMeta & { env?: { DEV?: boolean } };
    if (meta.env?.DEV) {
      console.error("[ErrorBoundary]", error, info);
    }
    if (this.props.onError) {
      this.props.onError(error, info);
    }
  }

  reset = () => {
    this.setState({ error: null });
  };

  render() {
    const { error } = this.state;
    if (!error) return this.props.children;

    const { fallback } = this.props;
    if (typeof fallback === "function") {
      return fallback(error, this.reset);
    }
    if (fallback !== undefined) {
      return fallback;
    }

    return (
      <div className="error-boundary-fallback" role="alert" aria-live="assertive">
        <div className="error-boundary-card">
          <h2>문제가 발생했어요 / Something went wrong</h2>
          <p>화면을 표시하는 중 오류가 발생했습니다. 새로고침해 주세요.</p>
          <p className="error-boundary-message">{error.message}</p>
          <div className="error-boundary-actions">
            <button type="button" onClick={this.reset}>다시 시도 / Retry</button>
            <button type="button" onClick={() => location.reload()}>새로고침 / Reload</button>
          </div>
        </div>
      </div>
    );
  }
}

export default ErrorBoundary;

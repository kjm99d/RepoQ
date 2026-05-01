import { useEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import "./styles.css";
import { AppProviders } from "./app/AppProviders";
import { ErrorBoundary } from "./components/ErrorBoundary";
import { setOnUnauthorized } from "./api";
import { LanguageSwitcher, useI18n, useT, makeT, getAppLanguage } from "./i18n";
import { appName } from "./lib/uiText";
import { useRouteContext } from "./lib/RouteContext";
import { useUser } from "./auth/UserContext";
import { userInitial } from "./lib/userInitial";
import { PageHeader } from "./components/PageHeader";
import { LoginPage } from "./auth/LoginPage";
import { PasswordDialog } from "./auth/PasswordDialog";
import { SharedDashboardPage } from "./features/dashboard/SharedDashboardPage";
import { QAPage } from "./features/qa/QAPage";
import { AdminPage } from "./features/admin/AdminPage";
import { MobileDrawer } from "./components/MobileDrawer";

function App() {
  const { path } = useRouteContext();
  const { me, checking } = useUser();
  useI18n();
  const t = useT();

  useEffect(() => {
    document.title = t("shell.title");
  }, [t]);

  useEffect(() => {
    setOnUnauthorized(() => {
      if (location.pathname !== "/login") {
        location.href = "/login";
      }
    });
    return () => setOnUnauthorized(null);
  }, []);

  useEffect(() => {
    if (!checking && !me && path !== "/login") {
      location.href = "/login";
    }
  }, [checking, me, path]);

  if (path === "/login") {
    return <LoginPage />;
  }

  if (checking) {
    return <Splash />;
  }

  if (!me) {
    return <Splash />;
  }

  if ((path === "/admin" || path === "/logs") && me.role !== "admin") {
    return <Shell><Forbidden /></Shell>;
  }

  const inner = path === "/admin" || path === "/logs" ? <AdminPage /> : path === "/dashboard" ? <SharedDashboardPage /> : <QAPage />;
  return (
    <Shell>
      <ErrorBoundary
        fallback={(err, reset) => {
          const t = makeT(getAppLanguage());
          return (
            <div className="error-boundary-fallback" role="alert" aria-live="assertive">
              <div className="error-boundary-card">
                <h2>{t("common.errorBoundaryView")}</h2>
                <p>{err.message}</p>
                <div className="error-boundary-actions">
                  <button type="button" onClick={reset}>{t("common.retry")}</button>
                  <button type="button" onClick={() => location.reload()}>{t("common.reload")}</button>
                </div>
              </div>
            </div>
          );
        }}
      >
        {inner}
      </ErrorBoundary>
    </Shell>
  );
}

function Splash() {
  const t = useT();
  return <main className="splash"><div className="mark">RQ</div><span>{t("splash.preparing")}</span></main>;
}

function Shell({ children }: { children: React.ReactNode }) {
  const { path, navigate } = useRouteContext();
  const { me } = useUser();
  if (!me) throw new Error("Shell rendered without an authenticated user");
  const t = useT();
  const [passwordOpen, setPasswordOpen] = useState(false);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const passwordOpenTimerRef = useRef<number | null>(null);

  useEffect(() => () => {
    if (passwordOpenTimerRef.current !== null) {
      window.clearTimeout(passwordOpenTimerRef.current);
    }
  }, []);

  async function logout() {
    try {
      await fetch("/logout", { method: "POST", cache: "no-store" });
    } catch {
      alert(t("shell.logoutNetworkError"));
      return;
    }
    location.href = "/login";
  }

  function navigateAndClose(to: string) {
    navigate(to);
    setDrawerOpen(false);
  }

  function openPasswordDialog() {
    if (passwordOpenTimerRef.current !== null) {
      window.clearTimeout(passwordOpenTimerRef.current);
      passwordOpenTimerRef.current = null;
    }

    if (drawerOpen) {
      setDrawerOpen(false);
      passwordOpenTimerRef.current = window.setTimeout(() => {
        passwordOpenTimerRef.current = null;
        setPasswordOpen(true);
      }, 280);
      return;
    }

    setPasswordOpen(true);
  }

  const isAdminPage = path === "/admin" || path === "/logs";

  function currentPageLabel() {
    if (isAdminPage) return t("shell.operations");
    if (path === "/dashboard") return t("shell.dashboard");
    return "Q&A";
  }

  const navContent = (
    <>
      <nav className="main-nav" aria-label={t("shell.mainMenu")}>
        <div className="nav-section">
          <div className="nav-label">{t("shell.main")}</div>
          <button type="button" className={`nav-item ${path === "/dashboard" ? "active" : ""}`} onClick={() => navigateAndClose("/dashboard")}>
            <span className="menu-icon admin-icon" aria-hidden="true">DB</span>
            <span className="menu-copy"><strong>{t("shell.dashboard")}</strong><em>{t("shell.dashboardDesc")}</em></span>
          </button>
          <button type="button" className={`nav-item ${path === "/" ? "active" : ""}`} onClick={() => navigateAndClose("/")}>
            <span className="menu-icon qna-icon" aria-hidden="true">QA</span>
            <span className="menu-copy"><strong>Q&A</strong><em>{t("shell.description")}</em></span>
          </button>
        </div>
        {me.role === "admin" && (
          <div className="nav-section">
            <div className="nav-label">{t("shell.admin")}</div>
            <button type="button" className={`nav-item ${isAdminPage ? "active" : ""}`} onClick={() => navigateAndClose("/admin")}>
              <span className="menu-icon admin-icon" aria-hidden="true">OP</span>
              <span className="menu-copy"><strong>{t("shell.operations")}</strong><em>{t("shell.operationsDesc")}</em></span>
            </button>
          </div>
        )}
      </nav>
      <LanguageSwitcher />
      <div className="account">
        <div className="nav-label">{t("shell.signedInUser")}</div>
        <div className="account-card">
          <div className="account-avatar" aria-hidden="true">{userInitial(me)}</div>
          <div className="account-meta">
            <strong>{me.display_name || me.username}</strong>
            <span>@{me.username}</span>
            <div className="account-badges">
              <span className={`role-pill ${me.role}`}>{me.role === "admin" ? t("shell.adminRole") : t("shell.userRole")}</span>
              <span className="account-scope">{t("shell.teamScope")}</span>
            </div>
          </div>
        </div>
        <div className="account-actions">
          <button type="button" className="account-action secondary-action" onClick={openPasswordDialog}>{t("shell.changePassword")}</button>
          <button type="button" className="account-action logout-action" onClick={logout}>{t("shell.logout")}</button>
        </div>
      </div>
    </>
  );

  return (
    <div className="app-shell">
      {/* Mobile appbar — visible only on small screens via CSS */}
      <div className="mobile-appbar">
        <div className="mobile-appbar__brand">
          <div className="mark" aria-hidden="true">RQ</div>
          <span className="mobile-appbar__title">{currentPageLabel()}</span>
        </div>
        <button
          type="button"
          className="mobile-appbar__hamburger"
          aria-label={t("shell.menuOpen")}
          aria-expanded={drawerOpen}
          aria-controls="mobile-drawer"
          onClick={() => setDrawerOpen(true)}
        >
          ☰
        </button>
      </div>

      {/* Desktop sidebar */}
      <aside>
        <div className="brand-block">
          <div className="mark">RQ</div>
          <div>
            <strong>{appName}</strong>
            <span>RepoQ Answer Desk</span>
          </div>
        </div>
        {navContent}
      </aside>

      {/* Mobile drawer */}
      <MobileDrawer open={drawerOpen} onClose={() => setDrawerOpen(false)}>
        <div className="mobile-drawer__close">
          <button
            type="button"
            className="mobile-appbar__hamburger"
            aria-label={t("shell.menuClose")}
            onClick={() => setDrawerOpen(false)}
          >
            ✕
          </button>
        </div>
        {navContent}
      </MobileDrawer>

      <section className="workspace">{children}</section>
      {passwordOpen && <PasswordDialog onClose={() => setPasswordOpen(false)} />}
    </div>
  );
}

function Forbidden() {
  const t = useT();
  return <div className="page"><PageHeader eyebrow="Access" title={t("common.forbidden")} subtitle={t("common.forbiddenDesc")} /></div>;
}

const rootEl = document.getElementById("root");
if (!rootEl) throw new Error("missing root element");
createRoot(rootEl).render(
  <AppProviders>
    <ErrorBoundary
      fallback={(err, reset) => {
        const t = makeT(getAppLanguage());
        return (
          <div className="error-boundary-fallback" role="alert" aria-live="assertive">
            <div className="error-boundary-card">
              <h2>{t("common.errorBoundaryApp")}</h2>
              <p>{t("common.errorBoundaryAppDesc")}</p>
              <p className="error-boundary-message">{err.message}</p>
              <div className="error-boundary-actions">
                <button type="button" onClick={reset}>{t("common.retry")}</button>
                <button type="button" onClick={() => location.reload()}>{t("common.reload")}</button>
              </div>
            </div>
          </div>
        );
      }}
    >
      <App />
    </ErrorBoundary>
  </AppProviders>
);

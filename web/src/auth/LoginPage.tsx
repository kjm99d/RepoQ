import { useState } from "react";
import type { FormEvent } from "react";
import { api } from "../api";
import { LanguageSwitcher, useT } from "../i18n";
import { appName } from "../lib/uiText";
import { Spinner } from "../components/Spinner";
import type { User } from "../types";

export function LoginPage() {
  const t = useT();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    setBusy(true);
    try {
      const res = await api<{ user: User }>("/login", {
        method: "POST",
        body: JSON.stringify({ username, password })
      });
      // Full reload required: fresh i18n state and post-login session cookies must be re-read.
      location.href = res.user.role === "admin" ? "/admin" : "/";
    } catch (err) {
      setError(err instanceof Error ? err.message : t("auth.login.failed"));
    } finally {
      setBusy(false);
    }
  }


  return (
    <main className="login-page">
      <section className="login-hero" aria-label={t("auth.login.serviceIntro")}>
        <div className="hero-orb one" />
        <div className="hero-orb two" />
        <div className="login-hero-content">
          <span className="eyebrow">RepoQ Answer Desk</span>
          <h1>{t("auth.login.heroLead")}<br />{t("auth.login.heroAccent")}</h1>
          <p>{t("auth.login.heroDescription")}</p>
          <div className="login-feature-grid">
            <span>{t("auth.login.featureBranchAccess")}</span>
            <span>{t("auth.login.featureWorkspace")}</span>
            <span>{t("auth.login.featureEvidence")}</span>
          </div>
        </div>
      </section>
      <form className="login-panel" onSubmit={submit}>
        <LanguageSwitcher compact />
        <div className="login-heading">
          <div className="mark">RQ</div>
          <h1>{appName}</h1>
          <p>{t("auth.login.heading")}</p>
        </div>
        <label>
          {t("auth.login.username")}
          <input value={username} onChange={e => setUsername(e.target.value)} autoFocus autoComplete="username" />
        </label>
        <label>
          {t("auth.login.password")}
          <input value={password} onChange={e => setPassword(e.target.value)} type="password" autoComplete="current-password" />
        </label>
        {error && <div className="form-error" role="alert">{error}</div>}
        <button type="submit" disabled={busy} aria-busy={busy}>{busy ? <><Spinner /> {t("auth.login.checking")}</> : t("auth.login.submit")}</button>
      </form>
    </main>
  );
}

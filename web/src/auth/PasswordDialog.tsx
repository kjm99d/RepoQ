import { useEffect, useRef, useState } from "react";
import type { FormEvent } from "react";
import { api } from "../api";
import { useT } from "../i18n";
import { Spinner } from "../components/Spinner";
import { PanelTitle } from "../components/PanelTitle";
import { useModalA11y } from "../components/Modal";
import { useUser } from "./UserContext";
import type { StatusTone } from "../types";

export function PasswordDialog({ onClose }: { onClose: () => void }) {
  const t = useT();
  const { me } = useUser();
  const [form, setForm] = useState({ current_password: "", new_password: "", confirm_password: "" });
  const [status, setStatus] = useState<{ text: string; tone: StatusTone } | null>(null);
  const [saving, setSaving] = useState(false);
  const panelRef = useRef<HTMLElement | null>(null);
  const closeTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  useModalA11y(panelRef, onClose);

  useEffect(() => () => {
    if (closeTimerRef.current !== null) {
      clearTimeout(closeTimerRef.current);
      closeTimerRef.current = null;
    }
  }, []);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setStatus(null);
    if (form.new_password !== form.confirm_password) {
      setStatus({ text: t("auth.passwordChange.mismatch"), tone: "danger" });
      return;
    }
    setSaving(true);
    try {
      await api("/api/me/password", {
        method: "PUT",
        body: JSON.stringify({ current_password: form.current_password, new_password: form.new_password })
      });
      setStatus({ text: t("auth.passwordChange.success"), tone: "success" });
      closeTimerRef.current = setTimeout(() => {
        closeTimerRef.current = null;
        onClose();
      }, 800);
    } catch (err) {
      setStatus({ text: err instanceof Error ? err.message : t("auth.passwordChange.failed"), tone: "danger" });
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="modal-backdrop" role="presentation" onMouseDown={onClose}>
      <section ref={panelRef} className="modal-panel" role="dialog" aria-modal="true" aria-label={t("auth.passwordChange.title")} onMouseDown={e => e.stopPropagation()}>
        <div className="panel-head">
          <PanelTitle title={t("auth.passwordChange.title")} subtitle={t("auth.passwordChange.subtitle")} />
          <button type="button" className="text-button" onClick={onClose}>{t("auth.passwordChange.close")}</button>
        </div>
        <form className="stack-form" onSubmit={submit}>
          <input type="text" name="username" value={me?.username ?? ""} autoComplete="username" readOnly hidden />
          <label>{t("auth.passwordChange.currentPassword")}<input type="password" value={form.current_password} onChange={e => setForm({ ...form, current_password: e.target.value })} autoComplete="current-password" /></label>
          <label>{t("auth.passwordChange.newPassword")}<input type="password" value={form.new_password} onChange={e => setForm({ ...form, new_password: e.target.value })} autoComplete="new-password" /></label>
          <label>{t("auth.passwordChange.confirmNewPassword")}<input type="password" value={form.confirm_password} onChange={e => setForm({ ...form, confirm_password: e.target.value })} autoComplete="new-password" /></label>
          {status && <p className={`notice ${status.tone}`} role="status">{status.text}</p>}
          <button type="submit" disabled={saving || !form.current_password || !form.new_password}>{saving ? <><Spinner /> {t("auth.passwordChange.saving")}</> : t("auth.passwordChange.submit")}</button>
        </form>
      </section>
    </div>
  );
}

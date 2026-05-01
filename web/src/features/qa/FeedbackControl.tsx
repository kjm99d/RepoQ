import { useEffect, useState } from "react";
import { Spinner } from "../../components/Spinner";
import { useT } from "../../i18n";

export function FeedbackControl({ runID, rating, comment, saving, thanks, onSubmit }: { runID: number; rating: number; comment: string; saving: boolean; thanks: boolean; onSubmit: (runID: number, rating: number, comment: string) => void }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState(comment || "");
  useEffect(() => { setDraft(comment || ""); }, [comment]);
  const completed = rating !== 0;
  const label = rating > 0 ? t("qna.feedback.satisfied") : rating < 0 ? t("qna.feedback.needsImprovement") : t("qna.feedback.unrated");
  return (
    <div className={`answer-feedback ${rating > 0 ? "positive" : rating < 0 ? "negative" : ""} ${completed ? "completed" : ""}`}>
      {completed ? (
        <div className={`feedback-thanks ${thanks ? "animate" : ""}`} role="status" aria-live="polite">
          <span aria-hidden="true">✓</span>
          <strong>{t("qna.feedback.thanks")}</strong>
          <em>{label}{t("qna.feedback.recordedSuffix")}</em>
        </div>
      ) : (
        <>
          <div className="answer-feedback__row">
            <span>{t("qna.feedback.answerSatisfaction")} <b>{label}</b></span>
            <div>
              <button type="button" className="secondary" disabled={saving} onClick={() => onSubmit(runID, 1, draft)}>{t("qna.feedback.helpful")}</button>
              <button type="button" className="secondary" disabled={saving} onClick={() => setOpen(true)}>{t("qna.feedback.needsImprovement")}</button>
              <button type="button" className="ghost" disabled={saving} onClick={() => setOpen(v => !v)}>{open ? t("qna.feedback.close") : t("qna.feedback.addComment")}</button>
            </div>
          </div>
          {open && (
            <div className="answer-feedback__note">
              <textarea value={draft} onChange={e => setDraft(e.target.value)} placeholder={t("qna.feedback.placeholder")} />
              <button type="button" disabled={saving} onClick={() => onSubmit(runID, -1, draft)}>{saving ? <><Spinner /> {t("qna.feedback.saving")}</> : t("qna.feedback.rateNeedsImprovement")}</button>
            </div>
          )}
        </>
      )}
    </div>
  );
}

import React from "react";
import { Spinner } from "../../components/Spinner";
import { MarkdownMessage } from "../markdown/MarkdownMessage";
import { FeedbackControl } from "./FeedbackControl";
import { useQAContext } from "./QAContext";
import type { MessageItem } from "../../types";

export const Message = React.memo(function Message({ role, text, run_id, error, loading, feedback_rating = 0, feedback_comment = "", feedback_saving, feedback_thanks }: MessageItem) {
  const { t, onFeedback } = useQAContext();
  return (
    <article className={`message ${role} ${error ? "error" : ""}`}>
      <div className="message-role">{role === "user" ? t("qna.messages.me") : "RepoQ"}{role === "assistant" && <span className="message-mode-pill">{t("qna.messages.independentAnswer")}</span>}</div>
      <div className="message-text">
        {loading && <Spinner />}
        <MarkdownMessage text={text} />
      </div>
      {role === "assistant" && !loading && !error && !!run_id && (
        <FeedbackControl
          runID={run_id}
          rating={feedback_rating}
          comment={feedback_comment}
          saving={!!feedback_saving}
          thanks={!!feedback_thanks}
          onSubmit={onFeedback}
        />
      )}
    </article>
  );
});

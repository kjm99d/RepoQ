import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { api, streamAsk } from "../../api";
import { getAppLanguage, useT } from "../../i18n";
import { sessionID } from "../../lib/sessionID";
import { Spinner } from "../../components/Spinner";
import { PageHeader } from "../../components/PageHeader";
import { useDialog } from "../../components/Modal";
import { QNAWelcome } from "./QNAWelcome";
import { ScopeSelector } from "./ScopeSelector";
import { BranchSelector } from "./BranchSelector";
import { Message } from "./Message";
import { QAContextProvider } from "./QAContext";
import { branchValue, projectBranches } from "./branchHelpers";
import type { MessageItem, QuestionAccess, RepositorySummary, SourceSnippet, SSEvent } from "../../types";

export function QAPage() {
  const t = useT();
  const dialog = useDialog();
  const [question, setQuestion] = useState("");
  const [busy, setBusy] = useState(false);
  const [messages, setMessages] = useState<MessageItem[]>([]);
  const [summary, setSummary] = useState<RepositorySummary | null>(null);
  const [scope, setScope] = useState<QuestionAccess | null>(null);
  const [selectedProjectID, setSelectedProjectID] = useState("");
  const [selectedBranchName, setSelectedBranchName] = useState("");
  const [summaryError, setSummaryError] = useState("");
  const bottomRef = useRef<HTMLDivElement | null>(null);

  const scopeCheckFailedLabel = t("qna.messages.scopeCheckFailed");
  const questionScopeFailedLabel = t("qna.messages.questionScopeFailed");
  useEffect(() => {
    api<RepositorySummary>("/api/repositories/summary")
      .then(setSummary)
      .catch(err => setSummaryError(err instanceof Error ? err.message : scopeCheckFailedLabel));
    api<QuestionAccess>("/api/question-access")
      .then(setScope)
      .catch(err => setSummaryError(err instanceof Error ? err.message : questionScopeFailedLabel));
  }, [scopeCheckFailedLabel, questionScopeFailedLabel]);

  const scopeProjects = scope?.projects ?? [];
  const selectedProject = scopeProjects.find(project => String(project.id) === selectedProjectID);
  const questionBranches = projectBranches(selectedProject);
  const selectedBranch = questionBranches.find(branch => branchValue(branch) === selectedBranchName);
  const selectedRepositoryCount = selectedBranch ? selectedBranch.repository_count : 0;
  const selectedBranchLabel = selectedBranch?.name || t("qna.scope.branchUnselected");
  const scopeTitle = selectedProject?.name || t("qna.scope.projectUnselected");
  const rangeText = t("qna.scope.rangeText", { project: scopeTitle, branch: selectedBranchLabel, count: selectedRepositoryCount });
  const hasRequiredScope = !!selectedProject && !!selectedBranch && selectedRepositoryCount > 0;
  const scopeHelpText = !selectedProject
    ? t("qna.scope.selectProjectHelp")
    : !selectedBranch
      ? t("qna.scope.selectBranchHelp")
      : selectedRepositoryCount <= 0
        ? t("qna.scope.noBranchRepositories")
        : t("qna.scope.askWithSelected");
  const hasProjects = scope ? scope.project_count > 0 : (summary?.has_enabled_sources ?? false);
  const canAsk = !!question.trim() && !busy && (scope ? scope.has_access && hasRequiredScope : false);
  const showComposer = messages.length === 0;

  function changeProject(id: string) {
    setSelectedProjectID(id);
    setSelectedBranchName("");
  }

  useEffect(() => {
    if (messages.length > 0) {
      bottomRef.current?.scrollIntoView({ behavior: "smooth", block: "end" });
    }
  }, [messages.length]);

  const checkingScopeLabel = t("qna.messages.checkingScope");
  const processingErrorLabel = t("qna.messages.processingError");
  const requestFailedLabel = t("qna.messages.requestFailed");
  const feedbackSaveFailedLabel = t("qna.messages.feedbackSaveFailed");

  async function ask(nextQuestion?: string) {
    const q = (nextQuestion ?? question).trim();
    if (!q || busy || !scope || !scope.has_access || !hasRequiredScope) return;
    setQuestion("");
    setBusy(true);
    setMessages(prev => [...prev, { role: "user", text: q }, { role: "assistant", text: checkingScopeLabel, loading: true }]);
    let answer = "";
    let sources: SourceSnippet[] = [];
    try {
      await streamAsk<SSEvent>({
        question: q,
        session_id: sessionID(),
        language: getAppLanguage(),
        project_id: Number(selectedProjectID),
        branch_name: selectedBranchName
      }, evt => {
        if (evt.type === "status" && evt.content) updateLast(evt.content, false, true);
        if (evt.type === "sources") sources = evt.sources ?? [];
        if (evt.type === "text" && evt.content) {
          answer += evt.content;
          updateLast(answer, false, false);
        }
        if (evt.type === "error") {
          updateLast(evt.error || processingErrorLabel, true, false);
        }
        if (evt.type === "done") {
          setMessages(prev => prev.map((m, i) => i === prev.length - 1 ? { ...m, run_id: evt.run_id, sources, loading: false } : m));
        }
      });
    } catch (err) {
      updateLast(err instanceof Error ? err.message : requestFailedLabel, true, false);
    } finally {
      setBusy(false);
    }
  }

  const submitFeedback = useCallback(async (runID: number, rating: number, comment: string) => {
    setMessages(prev => prev.map(m => m.run_id === runID ? { ...m, feedback_saving: true } : m));
    try {
      await api(`/api/runs/${runID}/feedback`, { method: "PATCH", body: JSON.stringify({ rating, comment }) });
      setMessages(prev => prev.map(m => m.run_id === runID ? { ...m, feedback_rating: rating, feedback_comment: comment, feedback_saving: false, feedback_thanks: true } : m));
    } catch (err) {
      setMessages(prev => prev.map(m => m.run_id === runID ? { ...m, feedback_saving: false } : m));
      void dialog.alert(err instanceof Error ? err.message : feedbackSaveFailedLabel);
    }
  }, [feedbackSaveFailedLabel, dialog, setMessages]);

  function updateLast(text: string, error = false, loading = false) {
    setMessages(prev => prev.map((m, i) => i === prev.length - 1 ? { ...m, text, error, loading } : m));
  }

  const contextValue = useMemo(() => ({ t, onFeedback: submitFeedback }), [t, submitFeedback]);

  return (
    <QAContextProvider value={contextValue}>
    <div className="page qna-page">
      <PageHeader eyebrow="Answer Desk" title="Q&A" subtitle={t("qna.page.subtitle")} />
      <div className="qna-workspace">
        <section className="qna-session-notice" aria-label={t("qna.page.noticeAria")}>
          <div>
            <strong>{t("qna.page.independentMode")}</strong>
            <span>{t("qna.page.noticeBody")}</span>
          </div>
          {messages.length > 0 && <button type="button" className="secondary" disabled={busy} onClick={() => setMessages([])}>{t("qna.page.clearScreen")}</button>}
        </section>

        {showComposer && hasProjects && (
          <div className="composer" role="form" aria-label={t("qna.composer.questionInput")}>
            <div className="composer-title">
              <div>
                <strong>{t("qna.composer.title")}</strong>
                <span>{t("qna.composer.help")}</span>
              </div>
              <em className={busy ? "is-busy" : ""}>{busy ? <><Spinner /> {t("qna.composer.generatingAnswer")}</> : t("qna.composer.noPreviousContext")}</em>
            </div>
            <ScopeSelector scope={scope} selectedProjectID={selectedProjectID} onChange={changeProject} compact />
            <BranchSelector project={selectedProject} selectedProjectID={selectedProjectID} selectedBranchName={selectedBranchName} onChange={setSelectedBranchName} compact />
            {scope && <div className="qna-scope-summary compact" aria-label={t("qna.composer.currentScope")}>
              <span>{t("qna.composer.currentScope")}</span>
              <strong>{rangeText}</strong>
              <em>{scopeHelpText}</em>
            </div>}
            <textarea aria-label={t("qna.composer.questionInput")} value={question} disabled={!hasProjects} onChange={e => setQuestion(e.target.value)} onKeyDown={e => {
              if (e.key === "Enter" && !e.shiftKey) {
                e.preventDefault();
                ask();
              }
            }} placeholder={t("qna.composer.placeholder")} />
            <button type="button" disabled={!canAsk} onClick={() => ask()}>{busy ? <><Spinner /> {t("qna.page.processing")}</> : t("qna.composer.ask")}</button>
            <div className="composer-meta">
              <span>{t("qna.composer.enterHint")}</span>
              {scope && <span>{scopeHelpText}</span>}
            </div>
          </div>
        )}

        {messages.length === 0 && (
          <QNAWelcome
            summary={summary}
            scope={scope}
            selectedProjectID={selectedProjectID}
            selectedBranchName={selectedBranchName}
            onProjectChange={changeProject}
            onBranchChange={setSelectedBranchName}
            rangeText={rangeText}
            scopeHelpText={scopeHelpText}
            canAsk={canAsk}
            selectedRepositoryCount={selectedRepositoryCount}
            error={summaryError}
          />
        )}

        {showComposer && !hasProjects && scope && (
          <div className="composer composer-disabled" role="form" aria-label={t("qna.composer.questionInput")}>
            <textarea aria-label={t("qna.composer.questionInput")} disabled placeholder={t("qna.composer.placeholder")} />
            <button type="button" disabled>{t("qna.composer.ask")}</button>
          </div>
        )}

        <div className={`conversation ${messages.length === 0 ? "is-empty" : ""}`} aria-live="polite">
          {messages.map((message, idx) => <Message key={idx} {...message} />)}
          <div ref={bottomRef} />
        </div>
        {messages.length > 0 && (
          <div className="qna-repeat-actions" aria-label={t("qna.page.nextQuestion")}>
            <div>
              <strong>{busy ? t("qna.page.generatingAnswerSentence") : t("qna.page.reviewDone")}</strong>
              <span>{busy ? t("qna.page.reopenAfterAnswer") : t("qna.page.newQuestionIndependent")}</span>
            </div>
            <button type="button" disabled={busy} onClick={() => { setMessages([]); setQuestion(""); }}>
              {busy ? <><Spinner /> {t("qna.page.processing")}</> : t("qna.page.askAgain")}
            </button>
          </div>
        )}
      </div>
    </div>
    </QAContextProvider>
  );
}

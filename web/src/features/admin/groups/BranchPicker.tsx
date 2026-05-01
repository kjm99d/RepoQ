import React, { useEffect, useMemo, useRef, useState } from "react";
import { useT } from "../../../i18n";

type BranchPickerProps = {
  id: string;
  value: string;
  branches: string[];
  status: string;
  onChange: (value: string) => void;
  onCommit?: (value: string) => void;
  placeholder?: string;
  label?: string;
  selectedLabel?: string;
};

export const BranchPicker = React.memo(function BranchPicker({
  id,
  value,
  branches,
  status,
  onChange,
  onCommit,
  placeholder,
  label,
  selectedLabel
}: BranchPickerProps) {
  const t = useT();
  const rootRef = useRef<HTMLDivElement>(null);
  const [inputValue, setInputValue] = useState(value || "");
  const [open, setOpen] = useState(false);
  const [showAll, setShowAll] = useState(false);
  const [activeIndex, setActiveIndex] = useState(0);

  const resolvedPlaceholder = placeholder ?? t("admin.branchPicker.defaultPlaceholder");
  const resolvedLabel = label ?? t("admin.branchPicker.label");
  const resolvedSelectedLabel = selectedLabel ?? t("admin.branchPicker.currentLabel");

  useEffect(() => {
    setInputValue(value || "");
  }, [value]);

  useEffect(() => {
    function closeFromOutside(event: MouseEvent) {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) {
        setOpen(false);
      }
    }
    document.addEventListener("mousedown", closeFromOutside);
    return () => document.removeEventListener("mousedown", closeFromOutside);
  }, []);

  const filteredBranches = useMemo(() => {
    const term = showAll ? "" : inputValue.trim().toLowerCase();
    if (!term) return branches;
    return branches.filter(branch => branch.toLowerCase().includes(term));
  }, [branches, inputValue, showAll]);
  const visibleBranches = filteredBranches.slice(0, 120);
  const activeBranch = visibleBranches[activeIndex];
  const listboxID = `${id}-listbox`;

  useEffect(() => {
    setActiveIndex(0);
  }, [inputValue, showAll, branches.length]);

  function openAllBranches() {
    setShowAll(true);
    setOpen(true);
  }

  function selectBranch(branch: string) {
    setInputValue(branch);
    onChange(branch);
    onCommit?.(branch);
    setOpen(false);
    setShowAll(false);
  }

  function handleInput(next: string) {
    setInputValue(next);
    onChange(next);
    setShowAll(false);
    setOpen(true);
  }

  function handleKeyDown(event: React.KeyboardEvent<HTMLInputElement>) {
    if (event.key === "ArrowDown") {
      event.preventDefault();
      if (!open) {
        openAllBranches();
        return;
      }
      setActiveIndex(index => Math.min(index + 1, Math.max(visibleBranches.length - 1, 0)));
    }
    if (event.key === "ArrowUp") {
      event.preventDefault();
      setActiveIndex(index => Math.max(index - 1, 0));
    }
    if (event.key === "Enter" && open && activeBranch) {
      event.preventDefault();
      selectBranch(activeBranch);
    }
    if (event.key === "Escape") {
      setOpen(false);
      setShowAll(false);
    }
  }

  const meta = branches.length
    ? showAll
      ? t("admin.branchPicker.metaAll", { count: branches.length })
      : t("admin.branchPicker.metaFiltered", { count: filteredBranches.length })
    : status;

  return (
    <div className="branch-combobox" ref={rootRef}>
      <div className="branch-combobox-control">
        <input
          value={inputValue}
          onFocus={openAllBranches}
          onChange={event => handleInput(event.target.value)}
          onKeyDown={handleKeyDown}
          placeholder={resolvedPlaceholder}
          role="combobox"
          aria-label={resolvedLabel}
          aria-autocomplete="list"
          aria-expanded={open}
          aria-controls={listboxID}
          aria-activedescendant={open && activeBranch ? `${id}-option-${activeIndex}` : undefined}
          autoComplete="off"
        />
        <button
          type="button"
          className="branch-combobox-toggle"
          aria-label={open ? t("admin.branchPicker.toggleClose") : t("admin.branchPicker.toggleOpen")}
          onMouseDown={event => event.preventDefault()}
          onClick={() => {
            if (open && showAll) {
              setOpen(false);
              setShowAll(false);
            } else {
              openAllBranches();
            }
          }}
        >
          <span aria-hidden="true">⌄</span>
        </button>
      </div>
      {open && (
        <div className="branch-menu" id={listboxID} role="listbox" aria-label={t("admin.branchPicker.menuLabel")}>
          <div className="branch-menu-meta">{meta}</div>
          {visibleBranches.length > 0 ? visibleBranches.map((branch, index) => (
            <button
              key={branch}
              id={`${id}-option-${index}`}
              type="button"
              role="option"
              aria-selected={branch === inputValue}
              className={`branch-option ${index === activeIndex ? "active" : ""}`}
              onMouseEnter={() => setActiveIndex(index)}
              onMouseDown={event => event.preventDefault()}
              onClick={() => selectBranch(branch)}
            >
              <span>{branch}</span>
              {branch === value && <em>{resolvedSelectedLabel}</em>}
            </button>
          )) : (
            <div className="branch-option empty" role="option" aria-selected="false">
              {branches.length ? t("admin.branchPicker.noResults") : t("admin.branchPicker.noBranches")}
            </div>
          )}
          {filteredBranches.length > visibleBranches.length && (
            <div className="branch-menu-more">{t("admin.branchPicker.moreCap", { count: visibleBranches.length })}</div>
          )}
        </div>
      )}
      <span className="field-help">{status}</span>
    </div>
  );
});

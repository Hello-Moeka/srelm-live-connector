import {
  useEffect,
  type ButtonHTMLAttributes,
  type InputHTMLAttributes,
  type ReactNode,
} from "react";
import { Minus, Plus, X } from "lucide-react";

interface StudioButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: "default" | "filled" | "ghost";
  size?: "sm" | "md";
  destructive?: boolean;
  loading?: boolean;
  icon?: ReactNode;
}

export function StudioButton({
  variant = "default",
  size = "md",
  destructive = false,
  loading = false,
  icon,
  children,
  className = "",
  disabled,
  type = "button",
  ...rest
}: StudioButtonProps) {
  const classes = [
    "st-btn",
    `st-btn-${variant}`,
    `st-btn-${size}`,
    destructive ? "is-destructive" : "",
    !children ? "is-icon-only" : "",
    className,
  ]
    .filter(Boolean)
    .join(" ");

  return (
    <button
      type={type}
      className={classes}
      disabled={disabled || loading}
      {...rest}
    >
      {loading ? <span className="st-spinner" aria-hidden="true" /> : icon}
      {children ? <span>{children}</span> : null}
    </button>
  );
}

interface StudioInputProps
  extends Omit<InputHTMLAttributes<HTMLInputElement>, "onChange" | "value"> {
  value: string;
  onValueChange: (val: string) => void;
  clearable?: boolean;
}

export function StudioInput({
  value,
  onValueChange,
  clearable = false,
  className = "",
  ...rest
}: StudioInputProps) {
  return (
    <div className={`st-input-wrap ${className}`}>
      <input
        className="st-input"
        value={value}
        onChange={(e) => onValueChange(e.target.value)}
        {...rest}
      />
      {clearable && value ? (
        <button
          type="button"
          className="st-input-clear"
          aria-label="清空输入"
          onClick={() => onValueChange("")}
        >
          <X size={12} />
        </button>
      ) : null}
    </div>
  );
}

interface SelectItem {
  value: string;
  label: string;
  disabled?: boolean;
}

interface StudioSelectProps {
  value: string;
  items: SelectItem[];
  onValueChange: (value: string) => void;
  "aria-label"?: string;
}

export function StudioSelect({
  value,
  items,
  onValueChange,
  "aria-label": ariaLabel,
}: StudioSelectProps) {
  return (
    <select
      aria-label={ariaLabel}
      className="st-select"
      value={value}
      onChange={(e) => onValueChange(e.target.value)}
    >
      {items.map((item) => (
        <option key={item.value} value={item.value} disabled={item.disabled}>
          {item.label}
        </option>
      ))}
    </select>
  );
}

interface StudioSliderProps {
  value: number;
  min?: number;
  max?: number;
  step?: number;
  onValueChange: (val: number) => void;
  "aria-label"?: string;
}

export function StudioSlider({
  value,
  min = 0,
  max = 100,
  step = 1,
  onValueChange,
  "aria-label": ariaLabel,
}: StudioSliderProps) {
  const pct = max > min ? ((value - min) / (max - min)) * 100 : 0;
  return (
    <input
      type="range"
      aria-label={ariaLabel}
      className="st-slider"
      min={min}
      max={max}
      step={step}
      value={value}
      style={{ "--slider-pct": `${pct}%` } as React.CSSProperties}
      onChange={(e) => onValueChange(Number(e.target.value))}
    />
  );
}

interface StudioSwitchProps {
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  "aria-label"?: string;
}

export function StudioSwitch({
  checked,
  onCheckedChange,
  "aria-label": ariaLabel,
}: StudioSwitchProps) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={ariaLabel}
      className={`st-switch ${checked ? "is-on" : ""}`}
      onClick={() => onCheckedChange(!checked)}
    >
      <span className="st-switch-thumb" />
    </button>
  );
}

interface StudioStepperProps {
  value: number;
  min?: number;
  max?: number;
  step?: number;
  size?: "sm" | "md";
  onValueChange: (value: number) => void;
  "aria-label"?: string;
}

export function StudioStepper({
  value,
  min = 0,
  max = 999,
  step = 1,
  size = "md",
  onValueChange,
  "aria-label": ariaLabel,
}: StudioStepperProps) {
  return (
    <div className={`st-stepper st-stepper-${size}`} aria-label={ariaLabel}>
      <button
        type="button"
        className="st-stepper-btn"
        aria-label="减少"
        disabled={value <= min}
        onClick={() => onValueChange(Math.max(min, value - step))}
      >
        <Minus size={12} />
      </button>
      <span className="st-stepper-val">{value}</span>
      <button
        type="button"
        className="st-stepper-btn"
        aria-label="增加"
        disabled={value >= max}
        onClick={() => onValueChange(Math.min(max, value + step))}
      >
        <Plus size={12} />
      </button>
    </div>
  );
}

interface SegmentedItem {
  value: string;
  label: ReactNode;
}

interface StudioSegmentedProps {
  value: string;
  items: SegmentedItem[];
  size?: "sm" | "md";
  onValueChange: (value: string) => void;
  "aria-label"?: string;
}

export function StudioSegmented({
  value,
  items,
  size = "md",
  onValueChange,
  "aria-label": ariaLabel,
}: StudioSegmentedProps) {
  return (
    <div
      role="tablist"
      aria-label={ariaLabel}
      className={`st-segmented st-segmented-${size}`}
    >
      {items.map((item) => {
        const active = item.value === value;
        return (
          <button
            key={item.value}
            type="button"
            role="tab"
            aria-selected={active}
            className={`st-seg-item ${active ? "is-active" : ""}`}
            onClick={() => onValueChange(item.value)}
          >
            {item.label}
          </button>
        );
      })}
    </div>
  );
}

interface StudioModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  children: ReactNode;
  footer?: ReactNode;
}

export function StudioModal({
  open,
  onOpenChange,
  title,
  children,
  footer,
}: StudioModalProps) {
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onOpenChange(false);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onOpenChange]);

  if (!open) return null;

  return (
    <div
      className="st-modal-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label={title}
      onClick={() => onOpenChange(false)}
    >
      <div className="st-modal-panel" onClick={(e) => e.stopPropagation()}>
        <div className="st-modal-header">
          <h3 className="st-modal-title">{title}</h3>
          <button
            type="button"
            className="st-modal-close"
            aria-label="关闭"
            onClick={() => onOpenChange(false)}
          >
            <X size={15} />
          </button>
        </div>
        <div className="st-modal-body">{children}</div>
        {footer ? <div className="st-modal-footer">{footer}</div> : null}
      </div>
    </div>
  );
}

interface StudioDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: string;
  actions: ReactNode;
}

export function StudioDialog({
  open,
  onOpenChange,
  title,
  description,
  actions,
}: StudioDialogProps) {
  return (
    <StudioModal
      open={open}
      onOpenChange={onOpenChange}
      title={title}
      footer={<div className="st-dialog-actions">{actions}</div>}
    >
      {description ? <p className="st-dialog-desc">{description}</p> : null}
    </StudioModal>
  );
}

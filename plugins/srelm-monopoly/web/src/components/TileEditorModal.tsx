import { useEffect, useRef, useState } from "react";
import type { BoardTile, TileActionType } from "../types/monopoly";
import {
  StudioButton,
  StudioInput,
  StudioModal,
  StudioSelect,
  StudioStepper,
} from "./ui/StudioControls";

interface TileEditorModalProps {
  open: boolean;
  tileIndex: number | null;
  tile: BoardTile | null;
  canDelete: boolean;
  onOpenChange: (open: boolean) => void;
  onSave: (index: number, nextTile: BoardTile) => void;
  onDelete: (index: number) => void;
}

const ACTION_OPTIONS: { value: TileActionType; label: string }[] = [
  { value: "none", label: "普通格子（无特殊移动）" },
  { value: "random_teleport", label: "随机传送到其他选项" },
  { value: "forward", label: "前进 N 步" },
  { value: "backward", label: "后退 N 步" },
  { value: "back_to_start", label: "回到原点（起点）" },
  { value: "goto_finish", label: "直达终点" },
];

const TINT_OPTIONS = [
  { value: "", label: "默认主题色标" },
  { value: "#f472b6", label: "樱花粉（互动/撒娇）" },
  { value: "#0ea5e9", label: "晴空蓝（常规任务）" },
  { value: "#22c55e", label: "薄荷绿（加速/增益）" },
  { value: "#a855f7", label: "星霓紫（传送/神秘）" },
  { value: "#ef4444", label: "珊瑚红（后退/惩罚）" },
  { value: "#eab308", label: "琥珀金（直达/大奖）" },
];

export function TileEditorModal({
  open,
  tileIndex,
  tile,
  canDelete,
  onOpenChange,
  onSave,
  onDelete,
}: TileEditorModalProps) {
  const [title, setTitle] = useState("");
  const [subtitle, setSubtitle] = useState("");
  const [badge, setBadge] = useState("");
  const [actionType, setActionType] = useState<TileActionType>("none");
  const [actionSteps, setActionSteps] = useState(2);
  const [tint, setTint] = useState("");
  const wasOpenRef = useRef(false);
  const lastIdentityRef = useRef<string | null>(null);
  const tileRef = useRef(tile);
  tileRef.current = tile;

  const tileIdentity =
    open && tile && tileIndex !== null ? `${tileIndex}:${tile.id}` : null;

  useEffect(() => {
    const currentTile = tileRef.current;
    const isOpening = open && !wasOpenRef.current;
    const switchedTile =
      open && tileIdentity !== null && lastIdentityRef.current !== tileIdentity;
    if ((isOpening || switchedTile) && currentTile) {
      setTitle(currentTile.title);
      setSubtitle(currentTile.subtitle ?? "");
      setBadge(currentTile.badge ?? "");
      setActionType(currentTile.actionType);
      setActionSteps(currentTile.actionSteps ?? 2);
      setTint(currentTile.tint ?? "");
    }
    wasOpenRef.current = open;
    lastIdentityRef.current = tileIdentity;
  }, [open, tileIdentity]);

  if (!tile || tileIndex === null) return null;

  const needsSteps = actionType === "forward" || actionType === "backward";

  const handleSave = () => {
    onSave(tileIndex, {
      ...tile,
      title: title.trim() || `选项 #${tileIndex + 1}`,
      subtitle: subtitle.trim() || undefined,
      badge: badge.trim() || undefined,
      actionType,
      actionSteps: needsSteps ? actionSteps : undefined,
      tint: tint || undefined,
    });
    onOpenChange(false);
  };

  return (
    <StudioModal
      open={open}
      onOpenChange={onOpenChange}
      title={`编辑第 ${tileIndex + 1} 格`}
      footer={
        <div className="row-between" style={{ width: "100%" }}>
          <div>
            {canDelete ? (
              <StudioButton
                destructive
                onClick={() => {
                  onDelete(tileIndex);
                  onOpenChange(false);
                }}
              >
                删除此格
              </StudioButton>
            ) : null}
          </div>
          <div style={{ display: "flex", gap: 8 }}>
            <StudioButton onClick={() => onOpenChange(false)}>取消</StudioButton>
            <StudioButton variant="filled" onClick={handleSave}>
              保存修改
            </StudioButton>
          </div>
        </div>
      }
    >
      <div style={{ display: "flex", flexDirection: "column", gap: 14 }}>
        <div className="field-block">
          <label className="field-label">选项主标题</label>
          <StudioInput
            aria-label="选项主标题"
            value={title}
            onValueChange={setTitle}
            placeholder="例如：真心话 / 深情朗读弹幕指定小作文"
            clearable
          />
        </div>

        <div className="field-block">
          <label className="field-label">玩法补充说明（可选）</label>
          <StudioInput
            aria-label="玩法补充说明"
            value={subtitle}
            onValueChange={setSubtitle}
            placeholder="例如：对送礼观众软萌营业 15 秒"
            clearable
          />
        </div>

        <div className="field-block">
          <label className="field-label">额外机制（可选额外操作）</label>
          <StudioSelect
            aria-label="额外机制"
            value={actionType}
            items={ACTION_OPTIONS}
            onValueChange={(v) => setActionType(v as TileActionType)}
          />
        </div>

        {needsSteps ? (
          <div className="row-between">
            <span style={{ fontSize: 13, fontWeight: 700 }}>
              {actionType === "forward" ? "前进格数" : "后退格数"}
            </span>
            <StudioStepper
              aria-label="位移步数"
              value={actionSteps}
              onValueChange={setActionSteps}
              min={1}
              max={12}
              step={1}
            />
          </div>
        ) : null}

        <div className="field-block">
          <label className="field-label">右上角标签（可选）</label>
          <StudioInput
            aria-label="右上角标签"
            value={badge}
            onValueChange={setBadge}
            placeholder="例如：传送 / +2 步 / 终点"
            clearable
          />
        </div>

        <div className="field-block">
          <label className="field-label">卡片主题色</label>
          <StudioSelect
            aria-label="卡片主题色"
            value={tint}
            items={TINT_OPTIONS}
            onValueChange={setTint}
          />
        </div>
      </div>
    </StudioModal>
  );
}

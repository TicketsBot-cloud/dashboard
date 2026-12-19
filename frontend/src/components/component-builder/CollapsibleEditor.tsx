import { useId, type FC } from "react";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faCaretRight, faPlus } from "@fortawesome/free-solid-svg-icons";
import Button from "@/components/Button";
import Slider from "@/components/Slider";
import TextInput from "@/components/TextInput";
import { useFocusAfterRemove } from "@/hooks/useFocusAfterRemove";
import { useTouchedFields } from "@/hooks/useTouchedFields";
import { pendingBlockFocus } from "@/lib/block-focus";
import {
  MAX_COLLAPSIBLE_ITEMS,
  MAX_COLLAPSIBLE_TEXT_LENGTH,
  blockPositionLabels,
  collapsibleLabelError,
  countBlocks,
  createCollapsibleItem,
  type V2Collapsible,
  type V2CollapsibleItem,
  type V2Component,
} from "@/lib/component-tree";
import BlockList from "./BlockList";
import BlockShell from "./BlockShell";
import type { PickerPanel } from "./picker-panels";

interface CollapsibleEditorProps {
  value: V2Collapsible;
  onChange: (updated: V2Collapsible) => void;
  allowAvatarPlaceholder?: boolean;
  tree: V2Component[];
  onTreeChange: (next: V2Component[]) => void;
  onAnnounce: (message: string) => void;
  disabled?: boolean;
  budgetMax: number;
  availablePanels?: PickerPanel[];
  allPanels?: PickerPanel[];
  selectMenuModeOn?: boolean;
  saveAttempted?: boolean;
  blockErrors?: Map<string, string[]>;
}

const CollapsibleEditor: FC<CollapsibleEditorProps> = ({
  value,
  onChange,
  allowAvatarPlaceholder,
  tree,
  onTreeChange,
  onAnnounce,
  disabled,
  budgetMax,
  availablePanels,
  allPanels,
  selectMenuModeOn,
  saveAttempted = false,
  blockErrors,
}) => {
  const countId = useId();
  const reasonId = useId();
  const { shows, touch } = useTouchedFields(saveAttempted);
  const { targetRef: addRef, request: focusAddButton } = useFocusAfterRemove<HTMLButtonElement>();
  const labels = blockPositionLabels(tree);
  const collapsibleLabel = labels.get(value.id) ?? "Collapsible";
  const full = value.items.length >= MAX_COLLAPSIBLE_ITEMS;
  const budgetFull = countBlocks(tree) >= budgetMax;

  const setItem = (index: number, update: Partial<V2CollapsibleItem>) =>
    onChange({
      ...value,
      items: value.items.map((item, i) => (i === index ? { ...item, ...update } : item)),
    });

  const moveItem = (index: number, direction: "up" | "down") => {
    const swapWith = direction === "up" ? index - 1 : index + 1;
    const items = [...value.items];
    [items[index], items[swapWith]] = [items[swapWith], items[index]];
    onChange({ ...value, items });
    onAnnounce(
      `Moved Item ${index + 1} ${direction} to position ${swapWith + 1} of ${items.length}`,
    );
  };

  const removeItem = (index: number) => {
    const neighbour = value.items[index + 1] ?? value.items[index - 1];
    if (neighbour) pendingBlockFocus.id = neighbour.id;
    else focusAddButton();
    onChange({ ...value, items: value.items.filter((_, i) => i !== index) });
    onAnnounce(`Deleted Item ${index + 1}`);
  };

  const addItem = () => {
    onChange({ ...value, items: [...value.items, createCollapsibleItem()] });
    onAnnounce(`Added Item ${value.items.length + 1} to ${collapsibleLabel}`);
  };

  return (
    <div>
      {value.items.map((item, i) => (
        <BlockShell
          key={item.id}
          blockId={item.id}
          label={`Item ${i + 1}`}
          containerLabel={collapsibleLabel}
          icon={faCaretRight}
          canMoveUp={i > 0}
          canMoveDown={i < value.items.length - 1}
          onMoveUp={() => moveItem(i, "up")}
          onMoveDown={() => moveItem(i, "down")}
          canMoveOutOfContainer={false}
          onDelete={() => removeItem(i)}
          nested
          disabled={disabled}
          errors={saveAttempted ? blockErrors?.get(item.id) : undefined}
        >
          <div className="flex flex-col gap-3">
            <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
              <TextInput
                label="Label"
                value={item.label}
                maxLength={MAX_COLLAPSIBLE_TEXT_LENGTH}
                disabled={disabled}
                onChange={(label) => setItem(i, { label })}
                onBlur={() => touch(`${item.id}:label`)}
                error={shows(`${item.id}:label`) ? collapsibleLabelError(item.label) : undefined}
              />
              <TextInput
                label="Description"
                value={item.description ?? ""}
                maxLength={MAX_COLLAPSIBLE_TEXT_LENGTH}
                disabled={disabled}
                onChange={(description) => setItem(i, { description: description || undefined })}
              />
            </div>
            <Slider
              label="Expanded by default"
              value={item.expanded ?? false}
              disabled={disabled}
              onChange={(expanded) => setItem(i, { expanded })}
            />
            <BlockList
              blocks={item.components}
              tree={tree}
              onTreeChange={onTreeChange}
              allowAvatarPlaceholder={allowAvatarPlaceholder}
              nested
              insideCollapsible
              containerId={item.id}
              containerLabel={labels.get(item.id)}
              onAnnounce={onAnnounce}
              disabled={disabled}
              budgetMax={budgetMax}
              availablePanels={availablePanels}
              allPanels={allPanels}
              selectMenuModeOn={selectMenuModeOn}
              saveAttempted={saveAttempted}
              blockErrors={blockErrors}
            />
          </div>
        </BlockShell>
      ))}
      <div className="flex flex-wrap items-center gap-3">
        <Button
          ref={addRef}
          variant="dashed"
          onClick={addItem}
          disabled={disabled}
          visuallyDisabled={full || budgetFull}
          aria-describedby={budgetFull && !full ? `${countId} ${reasonId}` : countId}
          title={
            full
              ? `Maximum of ${MAX_COLLAPSIBLE_ITEMS} items per collapsible`
              : budgetFull
                ? "No space left for more blocks"
                : undefined
          }
          className="text-sm font-medium w-fit"
        >
          <FontAwesomeIcon icon={faPlus} /> Add item
        </Button>
        <span id={countId} className="text-xs">
          {value.items.length}/{MAX_COLLAPSIBLE_ITEMS} items
        </span>
        {budgetFull && !full && (
          <span id={reasonId} hidden>
            No space left for more blocks
          </span>
        )}
      </div>
    </div>
  );
};

export default CollapsibleEditor;

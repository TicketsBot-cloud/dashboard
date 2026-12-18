import { useId, type FC } from "react";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faPlus } from "@fortawesome/free-solid-svg-icons";
import Button from "@/components/Button";
import { useFocusAfterRemove } from "@/hooks/useFocusAfterRemove";
import {
  MAX_ROW_BUTTONS,
  createOverflowMenu,
  type V2ButtonRow,
  type V2ButtonRowButton,
} from "@/lib/component-tree";
import ButtonFields from "./ButtonFields";
import OverflowMenuEditor from "./OverflowMenuEditor";
import type { PickerPanel } from "./picker-panels";

interface ButtonRowEditorProps {
  value: V2ButtonRow;
  onChange: (updated: V2ButtonRow) => void;
  unplacedPanels?: PickerPanel[];
  allPanels?: PickerPanel[];
  saveAttempted?: boolean;
  overflowMenusEnabled?: boolean;
}

const ButtonRowEditor: FC<ButtonRowEditorProps> = ({
  value,
  onChange,
  unplacedPanels,
  allPanels = [],
  saveAttempted = false,
  overflowMenusEnabled = false,
}) => {
  const hintId = useId();
  const { targetRef: addRef, request: focusAddButton } = useFocusAfterRemove<HTMLButtonElement>();
  const rowFull = value.buttons.length >= MAX_ROW_BUTTONS;

  const setButton = (index: number, button: V2ButtonRowButton) =>
    onChange({ ...value, buttons: value.buttons.map((b, i) => (i === index ? button : b)) });

  const removeButton = (index: number) => {
    focusAddButton();
    onChange({ ...value, buttons: value.buttons.filter((_, i) => i !== index) });
  };

  const addButton = (button: V2ButtonRowButton) => {
    if (rowFull) return;
    onChange({ ...value, buttons: [...value.buttons, button] });
  };

  return (
    <div className="flex flex-col gap-3">
      {value.buttons.map((b, i) =>
        b.kind === "overflow_menu" ? (
          <OverflowMenuEditor
            key={b.id}
            name={`Button ${i + 1}`}
            groups={b.groups}
            onChange={(groups) => setButton(i, { ...b, groups })}
            onRemove={() => removeButton(i)}
            unplacedPanels={unplacedPanels}
            allPanels={allPanels}
            saveAttempted={saveAttempted}
          />
        ) : (
          <ButtonFields
            key={b.id}
            value={b}
            name={`Button ${i + 1}`}
            onChange={(updated) => setButton(i, updated)}
            onRemove={() => removeButton(i)}
            unplacedPanels={unplacedPanels}
            allPanels={allPanels}
            saveAttempted={saveAttempted}
          />
        ),
      )}
      <div className="flex flex-wrap items-center gap-3">
        <Button
          ref={addRef}
          variant="dashed"
          onClick={() => addButton({ id: crypto.randomUUID(), label: "", url: "" })}
          visuallyDisabled={rowFull}
          aria-describedby={`${hintId}-count`}
          title={rowFull ? `Maximum of ${MAX_ROW_BUTTONS} buttons per row` : undefined}
          className="text-sm font-medium w-fit"
        >
          <FontAwesomeIcon icon={faPlus} /> Add button
        </Button>
        {overflowMenusEnabled && (
          <Button
            variant="dashed"
            onClick={() => addButton({ id: crypto.randomUUID(), ...createOverflowMenu() })}
            visuallyDisabled={rowFull}
            aria-describedby={`${hintId}-count`}
            title={rowFull ? `Maximum of ${MAX_ROW_BUTTONS} buttons per row` : undefined}
            className="text-sm font-medium w-fit"
          >
            <FontAwesomeIcon icon={faPlus} /> Add overflow menu
          </Button>
        )}
        <span id={`${hintId}-count`} className="text-xs">
          {value.buttons.length}/{MAX_ROW_BUTTONS} buttons
        </span>
      </div>
    </div>
  );
};

export default ButtonRowEditor;

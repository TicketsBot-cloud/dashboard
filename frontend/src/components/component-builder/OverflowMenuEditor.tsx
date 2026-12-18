import { useId, useState, type FC } from "react";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faEllipsis, faPlus, faTrash } from "@fortawesome/free-solid-svg-icons";
import Button from "@/components/Button";
import TextInput from "@/components/TextInput";
import { useFocusAfterRemove } from "@/hooks/useFocusAfterRemove";
import {
  MAX_BUTTON_LABEL_LENGTH,
  MAX_MENU_ITEMS,
  countMenuItems,
  createMenuGroup,
  type V2MenuGroup,
} from "@/lib/component-tree";
import ButtonFields from "./ButtonFields";
import type { PickerPanel } from "./picker-panels";

interface OverflowMenuEditorProps {
  groups: V2MenuGroup[];
  onChange: (groups: V2MenuGroup[]) => void;
  onRemove: () => void;
  name: string;
  unplacedPanels?: PickerPanel[];
  allPanels?: PickerPanel[];
  saveAttempted?: boolean;
}

const OverflowMenuEditor: FC<OverflowMenuEditorProps> = ({
  groups,
  onChange,
  onRemove,
  name,
  unplacedPanels,
  allPanels = [],
  saveAttempted = false,
}) => {
  const { targetRef: addGroupRef, request: focusAddGroup } =
    useFocusAfterRemove<HTMLButtonElement>();
  const { targetRef: addItemRef, request: focusAddItem } = useFocusAfterRemove<HTMLButtonElement>();
  const [addItemFocusGroup, setAddItemFocusGroup] = useState<string>();
  const countId = useId();
  const itemCount = countMenuItems(groups);
  const menuFull = itemCount >= MAX_MENU_ITEMS;
  const addProps = {
    visuallyDisabled: menuFull,
    "aria-describedby": countId,
    title: menuFull ? `Maximum of ${MAX_MENU_ITEMS} items per menu` : undefined,
  };

  const setGroup = (index: number, group: V2MenuGroup) =>
    onChange(groups.map((g, i) => (i === index ? group : g)));

  return (
    <div
      role="group"
      aria-label={name}
      className="p-3 rounded bg-gray-900/40 flex items-start gap-2"
    >
      <div className="flex-1 flex flex-col gap-3">
        <span className="flex items-center gap-2 text-sm text-gray-200">
          <FontAwesomeIcon icon={faEllipsis} className="text-gray-400" aria-hidden="true" />
          Overflow menu
        </span>
        {groups.map((group, g) => (
          <div
            key={group.id}
            role="group"
            aria-label={`Group ${g + 1}`}
            className="flex flex-col gap-2 border-l-2 border-gray-600 pl-3"
          >
            <div className="flex items-start gap-2">
              <TextInput
                className="flex-1"
                label={`Group ${g + 1} label (optional)`}
                value={group.label ?? ""}
                maxLength={MAX_BUTTON_LABEL_LENGTH}
                onChange={(label) => setGroup(g, { ...group, label })}
              />
              <Button
                variant="ghost"
                size="icon"
                title={`Remove group ${g + 1}`}
                aria-label={`Remove group ${g + 1}`}
                onClick={() => {
                  focusAddGroup();
                  onChange(groups.filter((_, i) => i !== g));
                }}
                className="mt-6 text-red-300 hover:text-red-200"
              >
                <FontAwesomeIcon icon={faTrash} aria-hidden="true" />
              </Button>
            </div>
            {group.items.map((item, i) => (
              <ButtonFields
                key={item.id}
                value={item}
                name={`Item ${i + 1}`}
                menuItem
                onChange={(updated) =>
                  setGroup(g, {
                    ...group,
                    items: group.items.map((it, j) => (j === i ? updated : it)),
                  })
                }
                onRemove={() => {
                  setAddItemFocusGroup(group.id);
                  focusAddItem();
                  setGroup(g, { ...group, items: group.items.filter((_, j) => j !== i) });
                }}
                unplacedPanels={unplacedPanels}
                allPanels={allPanels}
                saveAttempted={saveAttempted}
              />
            ))}
            <Button
              ref={group.id === addItemFocusGroup ? addItemRef : undefined}
              variant="dashed"
              {...addProps}
              onClick={() =>
                setGroup(g, {
                  ...group,
                  items: [...group.items, { id: crypto.randomUUID(), label: "", url: "" }],
                })
              }
              className="text-sm font-medium w-fit"
            >
              <FontAwesomeIcon icon={faPlus} /> Add item
            </Button>
          </div>
        ))}
        <div className="flex flex-wrap items-center gap-3">
          <Button
            ref={addGroupRef}
            variant="dashed"
            {...addProps}
            onClick={() => onChange([...groups, createMenuGroup()])}
            className="text-sm font-medium w-fit"
          >
            <FontAwesomeIcon icon={faPlus} /> Add group
          </Button>
          <span id={countId} className="text-xs">
            {itemCount}/{MAX_MENU_ITEMS} items
          </span>
        </div>
      </div>
      <Button
        variant="ghost"
        size="icon"
        title={`Remove ${name.toLowerCase()}`}
        aria-label={`Remove ${name.toLowerCase()}`}
        onClick={onRemove}
        className="mt-1 text-red-300 hover:text-red-200"
      >
        <FontAwesomeIcon icon={faTrash} aria-hidden="true" />
      </Button>
    </div>
  );
};

export default OverflowMenuEditor;

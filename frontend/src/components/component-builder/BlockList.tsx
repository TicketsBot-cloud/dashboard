import { useId, type FC } from "react";
import {
  addBlockAtTop,
  addBlockToContainer,
  blockLabel,
  countBlocks,
  createEmptyBlock,
  EMPTY_PANEL_SELECT_MESSAGE,
  getTopLevelContainers,
  moveBlock,
  moveBlockIntoContainer,
  moveBlockOutOfContainer,
  removeBlock,
  updateBlock,
  type V2Component,
} from "@/lib/component-tree";
import { pendingBlockFocus } from "@/lib/block-focus";
import BlockShell from "./BlockShell";
import AddBlockMenu from "./AddBlockMenu";
import ContainerEditor from "./ContainerEditor";
import CollapsibleEditor from "./CollapsibleEditor";
import SectionEditor from "./SectionEditor";
import TextDisplayEditor from "./TextDisplayEditor";
import MediaGalleryEditor from "./MediaGalleryEditor";
import SeparatorEditor from "./SeparatorEditor";
import ButtonRowEditor from "./ButtonRowEditor";
import { withOwnPanel, type PickerPanel } from "./picker-panels";
import { BLOCK_ICONS } from "./block-icons";

const PanelSelectSummary: FC<{ availablePanels?: PickerPanel[] }> = ({ availablePanels }) => {
  const names = (availablePanels ?? []).map((p) => p.label);
  if (names.length === 0) {
    return <p className="text-sm text-gray-300">{EMPTY_PANEL_SELECT_MESSAGE}</p>;
  }
  const fullList = names.join(", ");
  return (
    <p className="min-w-0 truncate text-sm text-gray-300" title={fullList}>
      Contains: {fullList}
    </p>
  );
};

interface BlockListProps {
  blocks: V2Component[];
  tree: V2Component[];
  onTreeChange: (next: V2Component[]) => void;
  allowAvatarPlaceholder?: boolean;
  nested: boolean;
  insideCollapsible?: boolean;
  containerId?: string;
  containerLabel?: string;
  onAnnounce: (message: string) => void;
  disabled?: boolean;
  budgetMax: number;
  availablePanels?: PickerPanel[];
  allPanels?: PickerPanel[];
  selectMenuModeOn?: boolean;
  saveAttempted?: boolean;
  blockErrors?: Map<string, string[]>;
}

const BlockList: FC<BlockListProps> = ({
  blocks,
  tree,
  onTreeChange,
  allowAvatarPlaceholder,
  nested,
  insideCollapsible,
  containerId,
  containerLabel,
  onAnnounce,
  disabled,
  budgetMax,
  availablePanels,
  allPanels,
  selectMenuModeOn,
  saveAttempted,
  blockErrors,
}) => {
  const addMenuFocusId = useId();
  const topLevelContainers = nested ? [] : getTopLevelContainers(tree);
  const budgetExhausted = countBlocks(tree) >= budgetMax;
  const canAddMore = !disabled && !budgetExhausted;

  return (
    <div>
      {blocks.map((block, index) => {
        const canMoveUp = index > 0;
        const canMoveDown = index < blocks.length - 1;
        const label = blockLabel(block.type);
        const shellLabel =
          blocks.length > 1 ? `${label} (${index + 1} of ${blocks.length})` : label;

        const handleMove = (direction: "up" | "down") => {
          onTreeChange(moveBlock(tree, block.id, direction));
          const newPosition = direction === "up" ? index : index + 2;
          onAnnounce(`Moved ${label} ${direction} to position ${newPosition} of ${blocks.length}`);
        };

        const handleMoveIntoContainer = (targetContainerId: string) => {
          const next = moveBlockIntoContainer(tree, block.id, targetContainerId);
          const target = getTopLevelContainers(next).find((c) => c.id === targetContainerId);
          pendingBlockFocus.id = block.id;
          onTreeChange(next);
          onAnnounce(`Moved ${label} into ${target?.label ?? "container"}`);
        };

        const handleMoveOutOfContainer = () => {
          pendingBlockFocus.id = block.id;
          onTreeChange(moveBlockOutOfContainer(tree, block.id));
          onAnnounce(`Moved ${label} out of ${containerLabel ?? "container"} to top level`);
        };

        const handleDelete = () => {
          pendingBlockFocus.id =
            (blocks[index + 1] ?? blocks[index - 1])?.id ?? containerId ?? addMenuFocusId;
          onTreeChange(removeBlock(tree, block.id));
          onAnnounce(`Deleted ${label}`);
        };

        const handleUpdate = (updated: V2Component) =>
          onTreeChange(updateBlock(tree, block.id, () => updated));

        return (
          <BlockShell
            key={block.id}
            blockId={block.id}
            label={shellLabel}
            containerLabel={nested ? containerLabel : undefined}
            icon={BLOCK_ICONS[block.type]}
            canMoveUp={canMoveUp}
            canMoveDown={canMoveDown}
            onMoveUp={() => handleMove("up")}
            onMoveDown={() => handleMove("down")}
            moveIntoContainerTargets={
              !nested && block.type !== "container" ? topLevelContainers : undefined
            }
            onMoveIntoContainer={handleMoveIntoContainer}
            canMoveOutOfContainer={nested && !insideCollapsible}
            onMoveOutOfContainer={handleMoveOutOfContainer}
            onDelete={handleDelete}
            nested={nested}
            disabled={disabled}
            errors={saveAttempted ? blockErrors?.get(block.id) : undefined}
          >
            {block.type === "container" && (
              <ContainerEditor
                value={block}
                onChange={handleUpdate}
                allowAvatarPlaceholder={allowAvatarPlaceholder}
                tree={tree}
                onTreeChange={onTreeChange}
                onAnnounce={onAnnounce}
                disabled={disabled}
                budgetMax={budgetMax}
                availablePanels={availablePanels}
                allPanels={allPanels}
                selectMenuModeOn={selectMenuModeOn}
                saveAttempted={saveAttempted}
                blockErrors={blockErrors}
              />
            )}
            {block.type === "collapsible" && (
              <CollapsibleEditor
                value={block}
                onChange={handleUpdate}
                allowAvatarPlaceholder={allowAvatarPlaceholder}
                tree={tree}
                onTreeChange={onTreeChange}
                onAnnounce={onAnnounce}
                disabled={disabled}
                budgetMax={budgetMax}
                availablePanels={availablePanels}
                allPanels={allPanels}
                selectMenuModeOn={selectMenuModeOn}
                saveAttempted={saveAttempted}
                blockErrors={blockErrors}
              />
            )}
            {block.type === "section" && (
              <SectionEditor
                value={block}
                onChange={handleUpdate}
                saveAttempted={saveAttempted}
                allowAvatarPlaceholder={allowAvatarPlaceholder}
                availablePanels={
                  availablePanels && allPanels && block.accessory?.kind === "panel_button"
                    ? withOwnPanel(availablePanels, allPanels, block.accessory.panel_id)
                    : availablePanels
                }
                allPanels={allPanels}
              />
            )}
            {block.type === "text_display" && (
              <TextDisplayEditor
                value={block}
                onChange={handleUpdate}
                saveAttempted={saveAttempted}
              />
            )}
            {block.type === "media_gallery" && (
              <MediaGalleryEditor
                value={block}
                onChange={handleUpdate}
                saveAttempted={saveAttempted}
                allowAvatarPlaceholder={allowAvatarPlaceholder}
              />
            )}
            {block.type === "separator" && (
              <SeparatorEditor value={block} onChange={handleUpdate} />
            )}
            {block.type === "button_row" && (
              <ButtonRowEditor
                value={block}
                onChange={handleUpdate}
                saveAttempted={saveAttempted}
                unplacedPanels={availablePanels}
                allPanels={allPanels}
              />
            )}
            {block.type === "panel_select" && (
              <PanelSelectSummary availablePanels={availablePanels} />
            )}
          </BlockShell>
        );
      })}
      {canAddMore && (
        <AddBlockMenu
          exclude={insideCollapsible ? ["container", "collapsible"] : nested ? ["container"] : []}
          tree={tree}
          availablePanels={availablePanels}
          selectMenuModeOn={selectMenuModeOn}
          containerLabel={nested ? containerLabel : undefined}
          focusId={addMenuFocusId}
          onAdd={(type) => {
            const newBlock = createEmptyBlock(type);
            const next =
              nested && containerId
                ? addBlockToContainer(tree, containerId, newBlock)
                : addBlockAtTop(tree, newBlock);
            // Taking the last slot unmounts every Add block trigger, so focus would otherwise be lost.
            if (countBlocks(next) >= budgetMax) pendingBlockFocus.id = newBlock.id;
            onTreeChange(next);
            onAnnounce(`Added ${blockLabel(type)}${containerLabel ? ` to ${containerLabel}` : ""}`);
          }}
        />
      )}
      {budgetExhausted && !disabled && !nested && (
        <p className="text-xs text-gray-400">No space left for more blocks.</p>
      )}
    </div>
  );
};

export default BlockList;

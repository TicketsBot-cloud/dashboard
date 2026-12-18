import {
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
  type FocusEvent as ReactFocusEvent,
  type KeyboardEvent as ReactKeyboardEvent,
} from "react";
import { createPortal } from "react-dom";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faArrowUpRightFromSquare, faEllipsis } from "@fortawesome/free-solid-svg-icons";
import { useFloatingDropdown } from "@/hooks/useFloatingDropdown";
import { emojiUrl } from "@/lib/discord-cdn";
import { isSafeUrl } from "@/lib/url";
import { BUTTON_STYLE_SECONDARY } from "@/constants/buttonStyles";

const ITEM_STYLE_DANGER = 2;
const ITEM_STYLE_LINK = 3;

export interface OverflowMenuGroup {
  label?: string;
  components?: Array<{
    style?: number;
    label?: string;
    description?: string;
    url?: string;
    emoji?: { name: string; id?: string; animated?: boolean };
    disabled?: boolean;
  }>;
}

export default function OverflowMenu({ groups = [] }: { groups?: OverflowMenuGroup[] }) {
  const [isOpen, setIsOpen] = useState(false);
  const menuId = useId();
  const triggerRef = useRef<HTMLButtonElement>(null);
  const dropdownRef = useRef<HTMLDivElement>(null);
  const close = useCallback(() => setIsOpen(false), []);

  const { position } = useFloatingDropdown({
    isOpen,
    triggerRef,
    dropdownRef,
    onClose: close,
    maxHeight: 320,
    minWidth: 220,
  });

  useEffect(() => {
    if (!isOpen) return;
    // The menu is portaled to the end of document.body, so tabbing from the trigger would skip it.
    dropdownRef.current?.focus();
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      setIsOpen(false);
      triggerRef.current?.focus();
    };
    document.addEventListener("keydown", handleKeyDown);
    return () => document.removeEventListener("keydown", handleKeyDown);
  }, [isOpen]);

  const handlePopupKeyDown = (e: ReactKeyboardEvent<HTMLDivElement>) => {
    if (e.key !== "Tab") return;
    const links = Array.from(e.currentTarget.querySelectorAll("a"));
    const leaving = e.shiftKey
      ? e.target === e.currentTarget || e.target === links[0]
      : e.target === (links[links.length - 1] ?? e.currentTarget);
    if (!leaving) return;
    e.preventDefault();
    setIsOpen(false);
    triggerRef.current?.focus();
  };

  const handlePopupBlur = (e: ReactFocusEvent<HTMLDivElement>) => {
    const next = e.relatedTarget;
    if (!(next instanceof Node)) return;
    if (dropdownRef.current?.contains(next) || triggerRef.current?.contains(next)) return;
    setIsOpen(false);
  };

  return (
    <>
      <button
        ref={triggerRef}
        type="button"
        aria-label="Overflow menu"
        aria-expanded={isOpen}
        aria-controls={isOpen ? menuId : undefined}
        onClick={() => setIsOpen((open) => !open)}
        className="inline-flex items-center justify-center h-8 px-3 rounded text-white cursor-pointer"
        style={{ backgroundColor: BUTTON_STYLE_SECONDARY }}
      >
        <FontAwesomeIcon icon={faEllipsis} aria-hidden="true" />
      </button>
      {isOpen &&
        createPortal(
          // eslint-disable-next-line jsx-a11y/no-noninteractive-element-interactions
          <div
            ref={dropdownRef}
            id={menuId}
            role="group"
            aria-label="Overflow menu"
            tabIndex={-1}
            onKeyDown={handlePopupKeyDown}
            onBlur={handlePopupBlur}
            className="fixed z-popover overflow-y-auto bg-[#2b2d31] rounded-lg p-1.5 shadow-[0_4px_16px_rgba(0,0,0,0.4)]"
            style={{
              top: position.top,
              left: position.left,
              width: position.width,
              maxHeight: position.maxHeight,
            }}
          >
            {groups.map((group, g) => (
              <div key={g}>
                {g > 0 && <div className="mx-1 my-1 border-t border-[#3f4147]" />}
                {group.label && (
                  <p className="px-2 pt-1.5 pb-1 text-xs font-semibold text-[#949ba4]">
                    {group.label}
                  </p>
                )}
                {(group.components ?? []).map((item, i) => {
                  const isLink = item.style === ITEM_STYLE_LINK;
                  const className = `flex items-center gap-2 px-2 py-1.5 rounded text-sm ${
                    item.style === ITEM_STYLE_DANGER ? "text-[#f23f43]" : "text-[#dbdee1]"
                  } ${item.disabled ? "opacity-50 cursor-not-allowed" : "hover:bg-[#404249] cursor-pointer"}`;
                  const content = (
                    <>
                      {item.emoji &&
                        (item.emoji.id && item.emoji.id !== "0" ? (
                          <img
                            src={emojiUrl(item.emoji.id, item.emoji.animated ?? false)}
                            alt={item.emoji.name}
                            className="w-5 h-5 shrink-0 object-contain"
                          />
                        ) : (
                          <span className="shrink-0">{item.emoji.name}</span>
                        ))}
                      <span className="flex flex-col flex-1 min-w-0">
                        <span className="font-medium leading-snug">{item.label || ""}</span>
                        {item.description && (
                          <span className="text-xs text-[#949ba4] leading-snug mt-0.5">
                            {item.description}
                          </span>
                        )}
                      </span>
                      {isLink && (
                        <FontAwesomeIcon
                          icon={faArrowUpRightFromSquare}
                          className="text-xs text-[#949ba4]"
                          aria-hidden="true"
                        />
                      )}
                    </>
                  );
                  return isLink && item.url && isSafeUrl(item.url) ? (
                    <a
                      key={i}
                      href={item.url}
                      target="_blank"
                      rel="noopener noreferrer"
                      className={className}
                    >
                      {content}
                    </a>
                  ) : (
                    <div key={i} className={className}>
                      {content}
                    </div>
                  );
                })}
              </div>
            ))}
          </div>,
          document.body,
        )}
    </>
  );
}

import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faChevronRight } from "@fortawesome/free-solid-svg-icons";
import type { DiscordComponentsProps } from "../types";
import DiscordComponents from "../DiscordComponents";

interface CollapsibleProps {
  entities?: DiscordComponentsProps["entities"];
  items?: Array<{
    preview_key?: string;
    label?: string;
    description?: string;
    expanded?: boolean;
    components?: DiscordComponentsProps["components"];
  }>;
}

export default function Collapsible({ items = [], entities }: CollapsibleProps) {
  return (
    <div className="my-1 w-full max-w-130 rounded-lg border border-[#3f4147] bg-[#242429] px-3 divide-y divide-[#3f4147]">
      {items.map((item, index) => (
        <details key={item.preview_key ?? index} open={item.expanded} className="group">
          <summary className="flex items-center gap-2 py-3 cursor-pointer list-none [&::-webkit-details-marker]:hidden">
            <span className="flex flex-col flex-1 min-w-0">
              <span className="truncate text-sm font-medium text-[#dbdee1]">{item.label}</span>
              {item.description && (
                <span className="line-clamp-2 text-xs text-[#949ba4] leading-snug mt-0.5">
                  {item.description}
                </span>
              )}
            </span>
            <FontAwesomeIcon
              icon={faChevronRight}
              className="shrink-0 text-xs text-[#dbdee1] group-open:rotate-90"
              aria-hidden="true"
            />
          </summary>
          <DiscordComponents
            components={item.components ?? []}
            entities={entities}
            className="mt-0! pb-3"
          />
        </details>
      ))}
    </div>
  );
}

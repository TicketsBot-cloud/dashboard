import type { GuildChannel, GuildRole, User } from "@/types";
import DiscordContent from "../DiscordContent";
import Button from "./Button";
import OverflowMenu, { type OverflowMenuGroup } from "./OverflowMenu";

interface SectionProps {
  entities?: {
    users: Record<string, User>;
    channels: Record<string, GuildChannel>;
    roles: Record<string, GuildRole>;
  };
  textComponents?: Array<{
    content: string;
  }>;
  accessory?: {
    type: number;
    media?: {
      url: string;
    };
    description?: string;
    spoiler?: boolean;
    size?: number;
    style?: number;
    custom_id?: string;
    emoji?: { name: string };
    label?: string;
    url?: string;
    disabled?: boolean;
    groups?: OverflowMenuGroup[];
  } | null;
}

// Indexed by Discord's thumbnail size; responsive sizes are shown at their desktop size.
const THUMBNAIL_SIZE_CLASSES = ["size-[85px]", "size-[85px]", "size-15", "size-15", "size-10"];

export default function Section({ textComponents = [], accessory = null, entities }: SectionProps) {
  return (
    <div className="flex items-start bg-black/10 rounded-lg p-3 mb-2">
      <div className="flex-1 flex flex-col gap-1.5 min-w-0">
        {textComponents.slice(0, 3).map((textComp, index) => (
          <DiscordContent
            key={index}
            content={textComp.content}
            entities={entities}
            profile="textDisplay"
            className="text-[15px]"
          />
        ))}
      </div>
      <div className="ml-3 flex items-center shrink-0">
        {accessory?.type === 11 && accessory.media?.url && (
          <img
            src={accessory.media.url}
            alt={`${accessory.spoiler ? "Spoiler: " : ""}${accessory.description || "Image"}`}
            className={`${THUMBNAIL_SIZE_CLASSES[accessory.size ?? 0] ?? THUMBNAIL_SIZE_CLASSES[0]} object-cover rounded-md ${accessory.spoiler ? "blur hover:blur-none" : ""}`}
          />
        )}
        {accessory?.type === 2 && (
          <Button
            button_style={accessory.style}
            custom_id={accessory.custom_id}
            emoji={accessory.emoji}
            label={accessory.label}
            url={accessory.url}
            disabled={accessory.disabled}
          />
        )}
        {accessory?.type === 25 && <OverflowMenu groups={accessory.groups} />}
      </div>
    </div>
  );
}

interface SdkBadgeProps {
  source: string;
}

const sdkConfig: Record<string, { bg: string; text: string; label: string }> = {
  'claude-code': { bg: 'bg-orange-100', text: 'text-orange-700', label: 'Claude Code' },
  'agent-sdk-python': { bg: 'bg-blue-100', text: 'text-blue-700', label: 'Python SDK' },
  'agent-sdk-typescript': { bg: 'bg-green-100', text: 'text-green-700', label: 'TS SDK' },
};

export function SdkBadge({ source }: SdkBadgeProps) {
  const config = sdkConfig[source] || { bg: 'bg-gray-100', text: 'text-gray-700', label: source };

  return (
    <span className={`text-xs px-2 py-0.5 rounded-full font-medium ${config.bg} ${config.text}`}>
      {config.label}
    </span>
  );
}

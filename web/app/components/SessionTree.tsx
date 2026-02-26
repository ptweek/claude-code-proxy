import { useState } from 'react';
import { ChevronDown, ChevronRight, Clock, Cpu, DollarSign } from 'lucide-react';
import { SdkBadge } from './SdkBadge';

interface TreeNodeRequest {
  requestId?: string;
  id?: number | string;
  timestamp?: string;
  routedModel?: string;
  originalModel?: string;
  sdkSource?: string;
  subagentType?: string;
  toolNames?: string;
  totalCostUsd?: number;
  durationMs?: number;
  body?: {
    model?: string;
  };
  response?: {
    statusCode: number;
    body?: {
      usage?: {
        input_tokens?: number;
        output_tokens?: number;
      };
    };
    responseTime: number;
  };
}

interface TreeNode {
  request: TreeNodeRequest;
  children: TreeNode[];
}

interface SessionTreeProps {
  tree: TreeNode[];
  onSelectRequest: (request: TreeNodeRequest) => void;
}

export function SessionTree({ tree, onSelectRequest }: SessionTreeProps) {
  if (!tree || tree.length === 0) {
    return (
      <div className="text-center text-gray-500 py-8">
        <p className="text-sm">No requests in this session</p>
      </div>
    );
  }

  return (
    <div className="space-y-1">
      {tree.map((node) => (
        <TreeNodeComponent
          key={node.request.requestId || String(node.request.id)}
          node={node}
          depth={0}
          onSelectRequest={onSelectRequest}
        />
      ))}
    </div>
  );
}

function TreeNodeComponent({
  node,
  depth,
  onSelectRequest,
}: {
  node: TreeNode;
  depth: number;
  onSelectRequest: (request: TreeNodeRequest) => void;
}) {
  const [expanded, setExpanded] = useState(true);
  const req = node.request;
  const hasChildren = node.children && node.children.length > 0;
  const model = req.routedModel || req.body?.model || '';
  const tokens =
    (req.response?.body?.usage?.input_tokens || 0) +
    (req.response?.body?.usage?.output_tokens || 0);

  const modelBadge = (() => {
    if (model.includes('opus')) return { bg: 'bg-purple-100', text: 'text-purple-700', label: 'Opus' };
    if (model.includes('sonnet')) return { bg: 'bg-indigo-100', text: 'text-indigo-700', label: 'Sonnet' };
    if (model.includes('haiku')) return { bg: 'bg-teal-100', text: 'text-teal-700', label: 'Haiku' };
    if (model.includes('gpt-4o')) return { bg: 'bg-green-100', text: 'text-green-700', label: 'GPT-4o' };
    if (model.includes('gpt')) return { bg: 'bg-green-100', text: 'text-green-700', label: 'GPT' };
    if (model.includes('o3')) return { bg: 'bg-amber-100', text: 'text-amber-700', label: 'O3' };
    return { bg: 'bg-gray-100', text: 'text-gray-700', label: model.split('-')[0] || 'API' };
  })();

  return (
    <div>
      <div
        className="flex items-center group"
        style={{ paddingLeft: `${depth * 24}px` }}
      >
        {/* Expand/collapse toggle */}
        <button
          onClick={() => hasChildren && setExpanded(!expanded)}
          className={`w-5 h-5 flex items-center justify-center flex-shrink-0 ${
            hasChildren ? 'text-gray-500 hover:text-gray-700 cursor-pointer' : 'text-transparent'
          }`}
        >
          {hasChildren &&
            (expanded ? (
              <ChevronDown className="w-3.5 h-3.5" />
            ) : (
              <ChevronRight className="w-3.5 h-3.5" />
            ))}
        </button>

        {/* Connecting line for children */}
        {depth > 0 && (
          <div className="w-4 h-px bg-gray-300 flex-shrink-0" />
        )}

        {/* Node card */}
        <div
          onClick={() => onSelectRequest(req)}
          className="flex-1 flex items-center space-x-2 px-3 py-2 rounded-lg border border-gray-200 bg-white hover:bg-gray-50 hover:border-gray-300 cursor-pointer transition-all group-hover:shadow-sm"
        >
          {/* Model badge */}
          <span className={`text-xs px-2 py-0.5 rounded-full font-semibold ${modelBadge.bg} ${modelBadge.text}`}>
            {modelBadge.label}
          </span>

          {/* Subagent type badge */}
          {req.subagentType && (
            <span className="text-xs px-2 py-0.5 bg-purple-100 text-purple-700 rounded-full font-medium">
              {req.subagentType}
            </span>
          )}

          {/* SDK badge */}
          {req.sdkSource && req.sdkSource !== 'claude-code' && (
            <SdkBadge source={req.sdkSource} />
          )}

          {/* Status */}
          {req.response?.statusCode && (
            <span
              className={`text-xs font-medium px-1.5 py-0.5 rounded ${
                req.response.statusCode >= 200 && req.response.statusCode < 300
                  ? 'bg-green-100 text-green-700'
                  : 'bg-red-100 text-red-700'
              }`}
            >
              {req.response.statusCode}
            </span>
          )}

          {/* Spacer */}
          <div className="flex-1" />

          {/* Metrics */}
          <div className="flex items-center space-x-3 text-xs text-gray-500">
            {tokens > 0 && (
              <span className="flex items-center space-x-1">
                <Cpu className="w-3 h-3" />
                <span>{tokens.toLocaleString()}</span>
              </span>
            )}
            {req.durationMs ? (
              <span className="flex items-center space-x-1">
                <Clock className="w-3 h-3" />
                <span>{(req.durationMs / 1000).toFixed(1)}s</span>
              </span>
            ) : null}
            {req.totalCostUsd ? (
              <span className="flex items-center space-x-1">
                <DollarSign className="w-3 h-3" />
                <span>${req.totalCostUsd.toFixed(4)}</span>
              </span>
            ) : null}
          </div>
        </div>
      </div>

      {/* Children */}
      {expanded && hasChildren && (
        <div className="relative">
          {/* Vertical connecting line */}
          <div
            className="absolute border-l border-gray-300"
            style={{
              left: `${depth * 24 + 10}px`,
              top: 0,
              bottom: '12px',
            }}
          />
          {node.children.map((child) => (
            <TreeNodeComponent
              key={child.request.requestId}
              node={child}
              depth={depth + 1}
              onSelectRequest={onSelectRequest}
            />
          ))}
        </div>
      )}
    </div>
  );
}

interface TimelineRequest {
  requestId: string;
  timestamp: string;
  durationMs?: number;
  routedModel?: string;
  subagentType?: string;
  body?: { model?: string };
}

interface SessionTimelineProps {
  requests: TimelineRequest[];
  sessionStart: string;
  sessionEnd: string;
}

function getModelColor(model?: string): string {
  if (!model) return 'bg-gray-400';
  if (model.includes('opus')) return 'bg-purple-500';
  if (model.includes('sonnet')) return 'bg-indigo-500';
  if (model.includes('haiku')) return 'bg-teal-500';
  if (model.includes('gpt')) return 'bg-green-500';
  if (model.includes('o3') || model.includes('o1')) return 'bg-amber-500';
  return 'bg-gray-400';
}

export function SessionTimeline({ requests, sessionStart, sessionEnd }: SessionTimelineProps) {
  const start = new Date(sessionStart).getTime();
  const end = new Date(sessionEnd).getTime();
  const totalDuration = Math.max(end - start, 1);

  return (
    <div className="bg-white border border-gray-200 rounded-lg p-4">
      <div className="text-xs font-medium text-gray-500 uppercase tracking-wider mb-3">Timeline</div>
      <div className="relative h-10 bg-gray-100 rounded-lg overflow-hidden">
        {requests.map((req) => {
          const reqStart = new Date(req.timestamp).getTime();
          const left = ((reqStart - start) / totalDuration) * 100;
          const width = Math.max(1, ((req.durationMs || 100) / totalDuration) * 100);
          const model = req.routedModel || req.body?.model;

          return (
            <div
              key={req.requestId}
              className={`absolute top-1 h-8 rounded opacity-80 hover:opacity-100 transition-opacity cursor-pointer ${getModelColor(model)}`}
              style={{
                left: `${Math.min(left, 99)}%`,
                width: `${Math.max(width, 0.5)}%`,
                minWidth: '4px',
              }}
              title={`${req.subagentType || model || 'request'} - ${req.durationMs || 0}ms`}
            />
          );
        })}
      </div>
      <div className="flex justify-between mt-1">
        <span className="text-xs text-gray-400">
          {new Date(sessionStart).toLocaleTimeString()}
        </span>
        <span className="text-xs text-gray-400">
          {new Date(sessionEnd).toLocaleTimeString()}
        </span>
      </div>
    </div>
  );
}

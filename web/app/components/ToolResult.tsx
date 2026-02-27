import { useState } from 'react';
import { ChevronDown, ChevronRight, CheckCircle, AlertCircle, FileText, Database, Clock, Code } from 'lucide-react';
import { formatValue, formatJSON, isComplexObject, truncateText } from '../utils/formatters';
import { CodeViewer } from './CodeViewer';

// ---------------------------------------------------------------------------
// StructuredJSONViewer – renders parsed JSON as readable cards instead of raw
// ---------------------------------------------------------------------------

function StructuredJSONViewer({ data, rawJSON }: { data: any; rawJSON: string }) {
  const [showRaw, setShowRaw] = useState(false);

  return (
    <div className="space-y-3">
      <JSONValue value={data} depth={0} />

      {/* Raw JSON toggle */}
      <div className="pt-2 border-t border-gray-100">
        <button
          onClick={() => setShowRaw(!showRaw)}
          className="flex items-center space-x-1.5 text-xs text-gray-500 hover:text-gray-700 transition-colors"
        >
          <Code className="w-3 h-3" />
          <span>{showRaw ? 'Hide' : 'Show'} raw JSON</span>
          {showRaw ? <ChevronDown className="w-3 h-3" /> : <ChevronRight className="w-3 h-3" />}
        </button>
        {showRaw && (
          <pre className="mt-2 text-xs text-gray-600 font-mono bg-gray-50 rounded-lg p-3 border border-gray-200 overflow-x-auto max-h-96 overflow-y-auto whitespace-pre-wrap">
            {rawJSON}
          </pre>
        )}
      </div>
    </div>
  );
}

/** Pick a human-friendly label for a card from its fields */
function pickCardLabel(obj: Record<string, any>): string | null {
  const candidates = ['title', 'name', 'label', 'id', 'source_id', 'key', 'filename', 'source'];
  for (const c of candidates) {
    if (typeof obj[c] === 'string' && obj[c].length > 0) return obj[c];
  }
  return null;
}

/** Recursively render a JSON value */
function JSONValue({ value, depth }: { value: any; depth: number }) {
  if (value === null || value === undefined) {
    return <span className="text-gray-400 text-sm italic">null</span>;
  }

  if (typeof value === 'boolean') {
    return <span className={`text-sm font-medium ${value ? 'text-green-600' : 'text-red-600'}`}>{String(value)}</span>;
  }

  if (typeof value === 'number') {
    return <span className="text-sm font-mono text-purple-600">{value}</span>;
  }

  if (typeof value === 'string') {
    // Short strings inline, long strings as block
    if (value.length <= 120) {
      return <span className="text-sm text-gray-700">{value}</span>;
    }
    return <p className="text-sm text-gray-700 leading-relaxed whitespace-pre-wrap">{value}</p>;
  }

  // Arrays
  if (Array.isArray(value)) {
    if (value.length === 0) {
      return <span className="text-sm text-gray-400 italic">empty list</span>;
    }

    // Array of objects → render as cards
    if (value.every(item => item && typeof item === 'object' && !Array.isArray(item))) {
      return (
        <div className="space-y-2">
          {value.map((item, i) => {
            const label = pickCardLabel(item);
            return (
              <ObjectCard key={i} obj={item} index={i} label={label} depth={depth} />
            );
          })}
        </div>
      );
    }

    // Array of primitives → compact list
    return (
      <div className="flex flex-wrap gap-1.5">
        {value.map((item, i) => (
          <span key={i} className="text-sm bg-gray-100 text-gray-700 px-2 py-0.5 rounded border border-gray-200">
            <JSONValue value={item} depth={depth + 1} />
          </span>
        ))}
      </div>
    );
  }

  // Plain object at top level → render key-value pairs
  if (typeof value === 'object') {
    return <ObjectFields obj={value} depth={depth} />;
  }

  return <span className="text-sm text-gray-700">{String(value)}</span>;
}

/** Render an object's fields as key-value rows */
function ObjectFields({ obj, depth }: { obj: Record<string, any>; depth: number }) {
  const entries = Object.entries(obj);
  if (entries.length === 0) {
    return <span className="text-sm text-gray-400 italic">empty object</span>;
  }

  return (
    <div className="space-y-2">
      {entries.map(([key, val]) => {
        const isLong = typeof val === 'string' && val.length > 120;
        const isNested = (typeof val === 'object' && val !== null);

        return (
          <div key={key} className={isLong || isNested ? 'space-y-1' : 'flex items-baseline gap-2'}>
            <span className="text-xs font-semibold text-gray-500 uppercase tracking-wide shrink-0">{formatKey(key)}</span>
            <div className={isLong || isNested ? '' : 'min-w-0'}>
              <JSONValue value={val} depth={depth + 1} />
            </div>
          </div>
        );
      })}
    </div>
  );
}

/** A collapsible card for an object inside an array */
function ObjectCard({ obj, index, label, depth }: { obj: Record<string, any>; index: number; label: string | null; depth: number }) {
  const [open, setOpen] = useState(depth === 0); // auto-expand top-level items

  return (
    <div className="border border-gray-200 rounded-lg overflow-hidden bg-white">
      <button
        onClick={() => setOpen(!open)}
        className="w-full flex items-center justify-between px-3 py-2 text-left hover:bg-gray-50 transition-colors"
      >
        <div className="flex items-center gap-2 min-w-0">
          <span className="text-xs text-gray-400 font-mono shrink-0">#{index + 1}</span>
          {label && (
            <span className="text-sm font-medium text-gray-800 truncate">{label}</span>
          )}
        </div>
        {open ? <ChevronDown className="w-3.5 h-3.5 text-gray-400 shrink-0" /> : <ChevronRight className="w-3.5 h-3.5 text-gray-400 shrink-0" />}
      </button>
      {open && (
        <div className="px-3 pb-3 pt-1 border-t border-gray-100">
          <ObjectFields obj={obj} depth={depth + 1} />
        </div>
      )}
    </div>
  );
}

/** Turn snake_case / camelCase keys into readable labels */
function formatKey(key: string): string {
  return key
    .replace(/_/g, ' ')
    .replace(/([a-z])([A-Z])/g, '$1 $2');
}

interface ToolResultProps {
  content: any;
  toolId?: string;
  isError?: boolean;
}

export function ToolResult({ content, toolId, isError = false }: ToolResultProps) {
  const [isExpanded, setIsExpanded] = useState(false);

  // Detect if this is likely code content from a Read tool
  const isCodeContent = (content: string): boolean => {
    if (typeof content !== 'string') return false;
    
    // Check for line numbers pattern (e.g., "     1→" from cat -n output)
    const hasLineNumbers = /^\s*\d+→/m.test(content);
    
    // Check for common code patterns
    const hasCodePatterns = (
      content.includes('function') ||
      content.includes('const ') ||
      content.includes('let ') ||
      content.includes('var ') ||
      content.includes('import ') ||
      content.includes('export ') ||
      content.includes('class ') ||
      content.includes('interface ') ||
      content.includes('type ') ||
      content.includes('def ') ||
      content.includes('if (') ||
      content.includes('for (') ||
      content.includes('while (') ||
      content.includes('{') && content.includes('}')
    );
    
    // Check for file extension indicators in the content
    const hasFileExtension = /\.(js|jsx|ts|tsx|py|rb|go|rs|java|cpp|c|h|cs|php|swift|kt|scala|r|sh|bash|sql|html|css|json|yaml|yml|toml|md|xml)$/m.test(content);
    
    return hasLineNumbers || (hasCodePatterns && content.length > 100);
  };

  // Extract code from cat -n format if present
  const extractCodeFromCatN = (content: string): { code: string; fileName?: string } => {
    if (typeof content !== 'string') return { code: content };
    
    // Check if this is cat -n output
    if (!/^\s*\d+→/m.test(content)) {
      return { code: content };
    }
    
    // Extract the code by removing line numbers
    const lines = content.split('\n');
    const codeLines = lines.map(line => {
      // Match line number pattern and extract the code part
      const match = line.match(/^\s*\d+→(.*)$/);
      return match ? match[1] : line;
    });
    
    return { code: codeLines.join('\n') };
  };

  // Handle different content structures
  const getDisplayContent = () => {
    // If content is a string, return it directly
    if (typeof content === 'string') {
      return content;
    }

    // If content has a 'text' property, use that
    if (content && typeof content === 'object' && 'text' in content) {
      return content.text;
    }

    // If content has a 'content' property, use that
    if (content && typeof content === 'object' && 'content' in content) {
      return content.content;
    }

    // If it's an array of content blocks, extract text from each
    if (Array.isArray(content)) {
      return content
        .map(item => {
          if (item && typeof item === 'object' && item.type === 'text' && typeof item.text === 'string') {
            return item.text;
          }
          return formatValue(item);
        })
        .join('\n');
    }

    // For complex objects, show JSON
    if (isComplexObject(content)) {
      return formatJSON(content);
    }

    // Fallback to string conversion
    return formatValue(content);
  };

  const displayContent = getDisplayContent();
  const isLargeContent = displayContent.length > 500;
  const shouldTruncate = isLargeContent && !isExpanded;
  const truncatedContent = shouldTruncate ? truncateText(displayContent, 500) : displayContent;

  // Determine if content should be rendered as JSON and try to pretty-print it
  let isJSONContent = isComplexObject(content);
  let parsedJSON: any = null;
  let prettyJSON = '';
  if (isJSONContent) {
    parsedJSON = content;
    prettyJSON = JSON.stringify(content, null, 2);
  } else if (typeof displayContent === 'string' && displayContent.trimStart().match(/^[{\[]/)) {
    try {
      parsedJSON = JSON.parse(displayContent);
      prettyJSON = JSON.stringify(parsedJSON, null, 2);
      isJSONContent = true;
    } catch {
      // Not valid JSON, leave as text
    }
  }

  // Check if this is code content
  const isCode = isCodeContent(displayContent);
  const { code: extractedCode } = isCode ? extractCodeFromCatN(displayContent) : { code: displayContent };

  const getResultConfig = () => {
    if (isError) {
      return {
        bgColor: 'bg-gradient-to-r from-red-50 to-pink-50',
        borderColor: 'border-red-200',
        accentColor: 'border-l-red-500',
        iconBg: 'bg-red-100',
        iconColor: 'text-red-600',
        titleColor: 'text-red-900',
        icon: <AlertCircle className="w-5 h-5" />,
        title: 'Tool Error'
      };
    }
    
    return {
      bgColor: 'bg-gradient-to-r from-emerald-50 to-green-50',
      borderColor: 'border-emerald-200',
      accentColor: 'border-l-emerald-500',
      iconBg: 'bg-emerald-100',
      iconColor: 'text-emerald-600',
      titleColor: 'text-emerald-900',
      icon: <CheckCircle className="w-5 h-5" />,
      title: 'Tool Result'
    };
  };

  const config = getResultConfig();

  return (
    <div className={`${config.bgColor} ${config.borderColor} ${config.accentColor} border border-l-4 rounded-xl p-5 shadow-sm hover:shadow-md transition-all duration-200`}>
      {/* Header */}
      <div className="flex items-center justify-between mb-4">
        <div className="flex items-center space-x-3">
          <div className={`w-10 h-10 ${config.iconBg} rounded-xl flex items-center justify-center shadow-sm`}>
            <div className={config.iconColor}>
              {config.icon}
            </div>
          </div>
          <div>
            <div className="flex items-center space-x-2">
              <span className={`font-semibold text-base ${config.titleColor}`}>
                {config.title}
              </span>
              <Database className="w-4 h-4 text-gray-500" />
            </div>
            {toolId && (
              <div className="flex items-center space-x-2 mt-1">
                <FileText className="w-3 h-3 text-gray-500" />
                <span className="text-xs text-gray-500 font-mono bg-white px-2 py-1 rounded-md border border-gray-200">
                  {toolId}
                </span>
              </div>
            )}
          </div>
        </div>
        
        {isLargeContent && !isJSONContent && (
          <button
            onClick={() => setIsExpanded(!isExpanded)}
            className="flex items-center space-x-2 text-xs text-gray-600 hover:text-gray-800 bg-white hover:bg-gray-50 px-3 py-2 rounded-lg border border-gray-200 transition-all duration-200"
          >
            {isExpanded ? (
              <ChevronDown className="w-3 h-3" />
            ) : (
              <ChevronRight className="w-3 h-3" />
            )}
            <span>{isExpanded ? 'Collapse' : 'Expand'}</span>
          </button>
        )}
      </div>

      {/* Content */}
      <div className="bg-white rounded-lg border border-gray-200 shadow-sm">
        <div className="p-4">
          {/* Content type indicator */}
          <div className="flex items-center justify-between mb-3 pb-2 border-b border-gray-100">
            <div className="flex items-center space-x-2 text-xs text-gray-600">
              <Clock className="w-3 h-3" />
              <span>Result received</span>
            </div>
            <div className="flex items-center space-x-2">
              <span className="text-xs text-gray-500 bg-gray-100 px-2 py-1 rounded-full">
                {isCode ? 'Code' : isJSONContent ? 'JSON' : 'Text'}
              </span>
              {!isCode && (
                <span className="text-xs text-gray-500 bg-gray-100 px-2 py-1 rounded-full">
                  {displayContent.length} chars
                </span>
              )}
            </div>
          </div>
          
          {/* Main content */}
          {isCode ? (
            <CodeViewer code={extractedCode} fileName={content.fileName} />
          ) : isJSONContent && parsedJSON !== null ? (
            <StructuredJSONViewer data={parsedJSON} rawJSON={prettyJSON} />
          ) : (
            <div 
              className="text-sm text-gray-700 whitespace-pre-wrap break-words leading-relaxed"
              dangerouslySetInnerHTML={{ 
                __html: truncatedContent.replace(/\n/g, '<br>') 
              }}
            />
          )}
          
          {/* Expand/collapse controls */}
          {shouldTruncate && !isCode && !isJSONContent && (
            <div className="mt-3 pt-3 border-t border-gray-200">
              <button
                onClick={() => setIsExpanded(true)}
                className="text-xs text-blue-600 hover:text-blue-800 underline transition-colors"
              >
                Show full content ({displayContent.length.toLocaleString()} characters)
              </button>
            </div>
          )}
        </div>
      </div>

      {/* Metadata */}
      {content && typeof content === 'object' && Object.keys(content).length > 1 && (
        <div className="mt-3">
          <details className="cursor-pointer group">
            <summary className="text-xs text-gray-600 hover:text-gray-800 transition-colors flex items-center space-x-1">
              <ChevronRight className="w-3 h-3 group-open:rotate-90 transition-transform" />
              <span>Show raw data structure</span>
            </summary>
            <div className="mt-2 bg-white rounded-lg border border-gray-200 p-3">
              <pre className="text-xs overflow-x-auto font-mono text-gray-700 bg-gray-50 rounded p-2">
                {formatJSON(content)}
              </pre>
            </div>
          </details>
        </div>
      )}
      
      {/* Result indicator */}
      <div className="mt-4 pt-3 border-t border-gray-200">
        <div className={`flex items-center space-x-2 text-xs ${config.titleColor}`}>
          <div className={`w-2 h-2 rounded-full ${isError ? 'bg-red-500' : 'bg-emerald-500'}`}></div>
          <span>{isError ? 'Execution failed' : 'Execution completed'}</span>
        </div>
      </div>
    </div>
  );
}
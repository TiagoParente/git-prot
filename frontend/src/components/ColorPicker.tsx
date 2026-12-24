import { Check, X } from 'lucide-react';

export const COLOR_PRESETS = [
  { hex: '#6e56cf', label: 'Violeta' },
  { hex: '#58a6ff', label: 'Azul' },
  { hex: '#3fb950', label: 'Verde' },
  { hex: '#e3b341', label: 'Âmbar' },
  { hex: '#ff7b72', label: 'Coral' },
  { hex: '#39c5cf', label: 'Ciano' },
  { hex: '#f778ba', label: 'Rosa' },
  { hex: '#8b949e', label: 'Cinza' },
];

interface ColorPickerProps {
  value: string;
  onChange: (hex: string) => void;
  label?: string;
}

export function ColorPicker({ value, onChange, label = 'Cor de destaque' }: ColorPickerProps) {
  const active = value.toLowerCase();

  return (
    <div>
      <span className="mb-1.5 block text-[12px] font-medium text-text-secondary">{label}</span>
      <div className="flex flex-wrap items-center gap-2">
        {COLOR_PRESETS.map((preset) => {
          const selected = active === preset.hex;
          return (
            <button
              key={preset.hex}
              type="button"
              onClick={() => onChange(selected ? '' : preset.hex)}
              title={preset.label}
              aria-label={`Selecionar cor ${preset.label}`}
              aria-pressed={selected}
              className={`flex h-6 w-6 items-center justify-center rounded-full border transition-transform hover:scale-110 ${
                selected ? 'border-text-primary ring-2 ring-[var(--focus-ring)]' : 'border-border-subtle'
              }`}
              style={{ backgroundColor: preset.hex }}
            >
              {selected && <Check size={12} strokeWidth={2.5} className="text-white drop-shadow" />}
            </button>
          );
        })}
        {value && (
          <button
            type="button"
            onClick={() => onChange('')}
            className="inline-flex h-6 items-center gap-1 rounded-full border border-border-subtle bg-elevated px-2 text-[11px] text-text-muted hover:bg-hover hover:text-text-primary"
          >
            <X size={11} />
            Limpar
          </button>
        )}
      </div>
    </div>
  );
}

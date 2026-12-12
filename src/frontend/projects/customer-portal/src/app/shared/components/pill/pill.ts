import { Component, HostBinding, Input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

export type PillVariant = 'neutral' | 'info' | 'success' | 'warning' | 'danger' | 'purple';
export type PillSize = 'sm' | 'md' | 'lg';

@Component({
  selector: 'app-pill',
  standalone: true,
  imports: [MatIconModule],
  templateUrl: './pill.html',
  styleUrl: './pill.scss',
})
export class Pill {
  /** Semantic colour of the pill. Maps to the shared chip tokens so it works in light and dark. */
  @Input() variant: PillVariant = 'neutral';

  /** sm = header counts, md = table/status pills, lg = prominent status strips. */
  @Input() size: PillSize = 'md';

  /** Shows a small status dot before the label. */
  @Input() dot = false;

  /** Optional Material icon rendered before the label. */
  @Input() icon = '';

  /** Uppercase the label (used by the billing-run status strip). */
  @Input() uppercase = false;

  @HostBinding('attr.data-variant') get dataVariant(): PillVariant {
    return this.variant;
  }

  @HostBinding('attr.data-size') get dataSize(): PillSize {
    return this.size;
  }

  @HostBinding('class.pill--uppercase') get isUppercase(): boolean {
    return this.uppercase;
  }
}

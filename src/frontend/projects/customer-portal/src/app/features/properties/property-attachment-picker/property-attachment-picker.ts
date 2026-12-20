import { Component, input, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { TranslateModule } from '@ngx-translate/core';

const allowedTypes = ['application/pdf', 'image/jpeg', 'image/png'];
const maxFileSize = 10 * 1024 * 1024;

@Component({
  selector: 'app-property-attachment-picker',
  standalone: true,
  imports: [MatButtonModule, MatIconModule, TranslateModule],
  templateUrl: './property-attachment-picker.html',
  styleUrl: './property-attachment-picker.scss',
})
export class PropertyAttachmentPicker {
  readonly prompt = input.required<string>();
  readonly disabled = input(false);
  readonly files = signal<File[]>([]);
  readonly rejectedFiles = signal<string[]>([]);

  onSelection(input: HTMLInputElement): void {
    this.addFiles(Array.from(input.files ?? []));
    input.value = '';
  }

  onDrop(event: DragEvent): void {
    event.preventDefault();
    this.addFiles(Array.from(event.dataTransfer?.files ?? []));
  }

  remove(file: File): void {
    this.files.update((files) => files.filter((item) => item !== file));
  }

  private addFiles(files: File[]): void {
    if (this.disabled()) return;

    const accepted: File[] = [];
    const rejected: string[] = [];
    for (const file of files) {
      const validFormat =
        /.(pdf|jpe?g|png)$/i.test(file.name) && (!file.type || allowedTypes.includes(file.type));
      if (validFormat && file.size > 0 && file.size <= maxFileSize) {
        accepted.push(file);
      } else {
        rejected.push(file.name);
      }
    }
    this.files.update((current) => [...current, ...accepted]);
    this.rejectedFiles.set(rejected);
  }
}

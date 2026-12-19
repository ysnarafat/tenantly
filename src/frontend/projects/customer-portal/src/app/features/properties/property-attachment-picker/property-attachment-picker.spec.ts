import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideTranslateService } from '@ngx-translate/core';
import { PropertyAttachmentPicker } from './property-attachment-picker';

describe('PropertyAttachmentPicker', () => {
  let fixture: ComponentFixture<PropertyAttachmentPicker>;
  let host: HTMLElement;

  beforeEach(() => {
    TestBed.configureTestingModule({
      imports: [PropertyAttachmentPicker],
      providers: [provideTranslateService()],
    });
    fixture = TestBed.createComponent(PropertyAttachmentPicker);
    fixture.componentRef.setInput('prompt', 'PROPERTY_ATTACHMENTS.FIELD.PROPERTY_PROMPT');
    fixture.detectChanges();
    host = fixture.nativeElement;
  });

  it('stages supported files from browsing and dropping and lets users remove them', () => {
    const input = host.querySelector<HTMLInputElement>('input[type=file]')!;
    const selection = new DataTransfer();
    selection.items.add(new File(['%PDF'], 'deed.pdf', { type: 'application/pdf' }));
    input.files = selection.files;
    input.dispatchEvent(new Event('change'));
    expect(input.value).toBe('');

    const drop = new DataTransfer();
    drop.items.add(new File(['photo'], 'cover.png', { type: 'image/png' }));
    drop.items.add(new File(['bad'], 'invalid.pdf', { type: 'text/plain' }));
    host
      .querySelector('.attachment-dropzone')!
      .dispatchEvent(new DragEvent('drop', { dataTransfer: drop, cancelable: true }));
    fixture.detectChanges();

    expect(fixture.componentInstance.files().map((file) => file.name)).toEqual([
      'deed.pdf',
      'cover.png',
    ]);
    expect(fixture.componentInstance.rejectedFiles()).toEqual(['invalid.pdf']);

    host.querySelector<HTMLButtonElement>('.attachment-chip button')!.click();
    expect(fixture.componentInstance.files().map((file) => file.name)).toEqual(['cover.png']);
  });

  it('uses a touch-friendly browse button and full-width file rows on narrow screens', () => {
    host.style.width = '280px';
    fixture.componentInstance.files.set([
      new File(['%PDF'], `${'long-filename'.repeat(12)}.pdf`, { type: 'application/pdf' }),
    ]);
    fixture.detectChanges();

    const dropzone = host.querySelector<HTMLElement>('.attachment-dropzone')!;
    const desktopPrompt = dropzone.querySelector('.attachment-desktop-prompt')!;
    const fileRow = host.querySelector<HTMLElement>('.attachment-chip')!;
    const remove = fileRow.querySelector('button')!;
    expect(getComputedStyle(desktopPrompt).display).toBe('none');
    expect(dropzone.offsetHeight).toBeGreaterThanOrEqual(48);
    expect(fileRow.offsetWidth).toBe(host.clientWidth);
    expect(remove.offsetHeight).toBeGreaterThanOrEqual(44);
    expect(host.scrollWidth).toBe(host.clientWidth);
  });
});

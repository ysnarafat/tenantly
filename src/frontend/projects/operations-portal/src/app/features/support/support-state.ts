import { Injectable, inject, signal } from '@angular/core';
import { HttpErrorResponse } from '@angular/common/http';
import { PortalMessages } from '../../portal-messages';
import { SupportApi } from './support-api';
import { SupportCase, SupportAgent, SupportMessage, SupportNote } from '../../operations-models';

@Injectable({ providedIn: 'root' })
export class SupportState {
  private readonly supportApi = inject(SupportApi);
  private readonly messages = inject(PortalMessages);

  private readonly agentsState = signal<SupportAgent[]>([]);
  get agents(): SupportAgent[] {
    return this.agentsState();
  }
  set agents(value: SupportAgent[]) {
    this.agentsState.set(value);
  }

  private readonly casesState = signal<SupportCase[]>([]);
  get cases(): SupportCase[] {
    return this.casesState();
  }
  set cases(value: SupportCase[]) {
    this.casesState.set(value);
  }

  private readonly selectedCaseState = signal<SupportCase | null>(null);
  get selectedCase(): SupportCase | null {
    return this.selectedCaseState();
  }
  set selectedCase(value: SupportCase | null) {
    this.selectedCaseState.set(value);
  }

  private readonly caseMessagesState = signal<SupportMessage[]>([]);
  get caseMessages(): SupportMessage[] {
    return this.caseMessagesState();
  }
  set caseMessages(value: SupportMessage[]) {
    this.caseMessagesState.set(value);
  }

  private readonly caseNotesState = signal<SupportNote[]>([]);
  get caseNotes(): SupportNote[] {
    return this.caseNotesState();
  }
  set caseNotes(value: SupportNote[]) {
    this.caseNotesState.set(value);
  }

  private readonly messageBodyState = signal<string>('');
  get messageBody(): string {
    return this.messageBodyState();
  }
  set messageBody(value: string) {
    this.messageBodyState.set(value);
  }

  private readonly noteBodyState = signal<string>('');
  get noteBody(): string {
    return this.noteBodyState();
  }
  set noteBody(value: string) {
    this.noteBodyState.set(value);
  }

  private readonly sendingMessageState = signal<boolean>(false);
  get sendingMessage(): boolean {
    return this.sendingMessageState();
  }
  set sendingMessage(value: boolean) {
    this.sendingMessageState.set(value);
  }

  private readonly sendingNoteState = signal<boolean>(false);
  get sendingNote(): boolean {
    return this.sendingNoteState();
  }
  set sendingNote(value: boolean) {
    this.sendingNoteState.set(value);
  }

  private readonly creatingCaseState = signal<boolean>(false);
  get creatingCase(): boolean {
    return this.creatingCaseState();
  }
  set creatingCase(value: boolean) {
    this.creatingCaseState.set(value);
  }

  private readonly newCaseState = signal<{
    organization_id: number;
    subject: string;
    description: string;
    priority: string;
  }>({ organization_id: 0, subject: '', description: '', priority: 'normal' });
  get newCase(): {
    organization_id: number;
    subject: string;
    description: string;
    priority: string;
  } {
    return this.newCaseState();
  }
  set newCase(value: {
    organization_id: number;
    subject: string;
    description: string;
    priority: string;
  }) {
    this.newCaseState.set(value);
  }
  createCase(): void {
    if (this.creatingCase) return;
    this.messages.clear();
    if (this.newCase.organization_id < 1) {
      this.messages.error = 'Select an organization before creating a support case.';
      return;
    }
    this.creatingCase = true;
    this.supportApi.createCase(this.newCase).subscribe({
      next: () => {
        this.creatingCase = false;
        this.messages.notice = 'Support case added.';
        this.newCase = { organization_id: 0, subject: '', description: '', priority: 'normal' };
        this.loadCases();
      },
      error: (error: HttpErrorResponse) => {
        this.creatingCase = false;
        this.messages.showError(error);
      },
    });
  }

  openCase(supportCase: SupportCase): void {
    this.selectedCase = supportCase;
    this.caseNotes = [];
    this.caseMessages = [];
    this.messageBody = '';
    this.noteBody = '';
    this.supportApi.notes(supportCase.id).subscribe({
      next: ({ notes }) => {
        if (this.selectedCase?.id === supportCase.id) this.caseNotes = notes;
      },
      error: (error: HttpErrorResponse) => this.messages.showError(error),
    });
    this.supportApi.messages(supportCase.id).subscribe({
      next: ({ messages }) => {
        if (this.selectedCase?.id === supportCase.id) this.caseMessages = messages;
      },
      error: (error: HttpErrorResponse) => this.messages.showError(error),
    });
  }

  changeCaseStatus(supportCase: SupportCase, status: string): void {
    this.supportApi.changeStatus(supportCase.id, status).subscribe({
      next: () => {
        supportCase.status = status;
        this.cases = this.cases.map((item) =>
          item.id === supportCase.id ? { ...item, status } : item
        );
        if (this.selectedCase?.id === supportCase.id) this.selectedCase = { ...supportCase };
        this.messages.notice = 'Support case status updated.';
      },
      error: (error: HttpErrorResponse) => this.messages.showError(error),
    });
  }

  assignCase(supportCase: SupportCase, assignedTo: number | string | null): void {
    const assignedToID = assignedTo === '' || assignedTo === null ? null : Number(assignedTo);
    this.supportApi.assign(supportCase.id, assignedToID).subscribe({
      next: () => {
        supportCase.assigned_to = assignedToID;
        this.cases = this.cases.map((item) =>
          item.id === supportCase.id ? { ...item, assigned_to: assignedToID } : item
        );
        if (this.selectedCase?.id === supportCase.id) this.selectedCase = { ...supportCase };
        this.messages.notice = 'Support case assignment updated.';
      },
      error: (error: HttpErrorResponse) => this.messages.showError(error),
    });
  }

  addMessage(): void {
    if (!this.selectedCase || !this.messageBody.trim() || this.sendingMessage) return;
    const caseId = this.selectedCase.id;
    const body = this.messageBody;
    this.sendingMessage = true;
    this.supportApi.addMessage(caseId, body).subscribe({
      next: (message) => {
        this.sendingMessage = false;
        if (this.selectedCase?.id === caseId) {
          this.caseMessages = [...this.caseMessages, message];
          if (this.messageBody === body) this.messageBody = '';
        }
      },
      error: (error: HttpErrorResponse) => {
        this.sendingMessage = false;
        this.messages.showError(error);
      },
    });
  }

  addNote(): void {
    if (!this.selectedCase || !this.noteBody.trim() || this.sendingNote) return;
    const caseId = this.selectedCase.id;
    const body = this.noteBody;
    this.sendingNote = true;
    this.supportApi.addNote(caseId, body).subscribe({
      next: (note) => {
        this.sendingNote = false;
        if (this.selectedCase?.id === caseId) {
          this.caseNotes = [...this.caseNotes, note];
          if (this.noteBody === body) this.noteBody = '';
        }
      },
      error: (error: HttpErrorResponse) => {
        this.sendingNote = false;
        this.messages.showError(error);
      },
    });
  }

  loadCases(): void {
    this.supportApi.cases().subscribe({
      next: ({ cases }) => (this.cases = cases),
      error: (error: HttpErrorResponse) => this.messages.showError(error),
    });
  }

  loadSupportAgents(): void {
    this.supportApi.agents().subscribe({
      next: ({ agents }) => (this.agents = agents),
      error: (error: HttpErrorResponse) => this.messages.showError(error),
    });
  }
}

import { Component, Input } from "@angular/core";
import { CommonModule } from "@angular/common";
import {
  LucideAngularModule,
  FileCheck,
  UserCheck,
  Scale,
  TriangleAlert,
  CircleQuestionMark,
  Building2,
  FileText,
  Shield,
  Lock,
  Mail,
  Cookie,
  CircleCheck,
  ShieldCheck,
  Settings,
} from "lucide-angular";
import {
  LEGAL_DOCUMENTS,
  LegalDocument,
  LegalDocumentKey,
  LegalSectionIcon,
} from "./legal-documents.data";

@Component({
  selector: "app-legal-content",
  standalone: true,
  imports: [CommonModule, LucideAngularModule],
  templateUrl: "./legal-content.component.html",
  styleUrl: "./legal-content.component.css",
})
export class LegalContentComponent {
  @Input({ required: true }) doc!: LegalDocumentKey;

  private readonly icons: Record<LegalSectionIcon, typeof FileCheck> = {
    "file-check": FileCheck,
    "user-check": UserCheck,
    scale: Scale,
    "alert-triangle": TriangleAlert,
    "help-circle": CircleQuestionMark,
    building: Building2,
    "file-text": FileText,
    shield: Shield,
    lock: Lock,
    mail: Mail,
    cookie: Cookie,
    "circle-check": CircleCheck,
    "shield-check": ShieldCheck,
    settings: Settings,
  };

  get document(): LegalDocument {
    return LEGAL_DOCUMENTS[this.doc];
  }

  getIcon(icon: LegalSectionIcon) {
    return this.icons[icon];
  }
}

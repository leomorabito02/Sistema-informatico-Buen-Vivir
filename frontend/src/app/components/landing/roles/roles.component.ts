import { Component } from "@angular/core";
import { CommonModule } from "@angular/common";
import {
  LucideAngularModule,
  BookOpen,
  Building2,
  FileText,
  Handshake,
  ShieldCheck,
  Sprout,
} from "lucide-angular";

interface LandingRoleItem {
  title: string;
  description: string;
  icon: typeof Sprout;
}

@Component({
  selector: "app-roles",
  standalone: true,
  imports: [CommonModule, LucideAngularModule],
  templateUrl: "./roles.component.html",
  styleUrl: "./roles.component.css",
})
export class RolesComponent {
  readonly roles: LandingRoleItem[] = [
    {
      title: "Participante",
      description:
        "Se suma al centro para recibir acompañamiento, capacitarse en cursos y talleres, armar su perfil y postularse a oportunidades laborales.",
      icon: Sprout,
    },
    {
      title: "Voluntario",
      description:
        "Acompaña de cerca a los participantes, colabora con las formaciones y apoya las actividades diarias del centro.",
      icon: Handshake,
    },
    {
      title: "Empresa",
      description:
        "Publica ofertas de empleo y pasantías para conectar a las personas del centro con un trabajo digno.",
      icon: Building2,
    },
    {
      title: "Responsable",
      description:
        "Coordina el funcionamiento del centro, habilita cuentas y supervisa los programas y contenidos.",
      icon: ShieldCheck,
    },
    {
      title: "Docente interno",
      description:
        "Dicta las formaciones del centro, registra asistencias y sigue el avance de los participantes.",
      icon: BookOpen,
    },
    {
      title: "Docente externo",
      description:
        "Comparte guías, materiales y recursos educativos abiertos en la biblioteca pública comunitaria.",
      icon: FileText,
    },
  ];
}

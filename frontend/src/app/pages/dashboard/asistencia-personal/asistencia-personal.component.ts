import { Component, OnInit, inject } from "@angular/core";
import { CommonModule } from "@angular/common";
import { ActivatedRoute } from "@angular/router";
import { CardModule } from "primeng/card";
import { ParticipanteResumen } from "../../../core/models/education.model";
import {
  ParticipantPickerComponent,
  etiquetaParticipante,
} from "../../../shared/components/participant-picker.component";
import { EmptyStateComponent } from "../../../shared/components/empty-state.component";
import { AsistenciaPersonalPanelComponent } from "../../../shared/components/asistencia-personal-panel/asistencia-personal-panel.component";

/**
 * Staff page for viewing and exporting a participant's consolidated attendance
 * (daily center attendance and course activity submissions).
 */
@Component({
  selector: "app-asistencia-personal",
  standalone: true,
  imports: [
    CommonModule,
    CardModule,
    ParticipantPickerComponent,
    EmptyStateComponent,
    AsistenciaPersonalPanelComponent,
  ],
  templateUrl: "./asistencia-personal.component.html",
  styleUrls: ["./asistencia-personal.component.css"],
})
export class AsistenciaPersonalComponent implements OnInit {
  private readonly route = inject(ActivatedRoute);

  selectedParticipanteId = "";
  selectedParticipanteNombre = "";

  ngOnInit(): void {
    const queryId = (
      this.route.snapshot.queryParamMap.get("participanteId") ?? ""
    ).trim();
    const queryNombre = (
      this.route.snapshot.queryParamMap.get("nombre") ?? ""
    ).trim();
    if (queryId) {
      this.selectedParticipanteId = queryId;
      this.selectedParticipanteNombre = queryNombre;
    }
  }

  onParticipanteSeleccionado(p: ParticipanteResumen | null): void {
    if (!p) {
      this.selectedParticipanteId = "";
      this.selectedParticipanteNombre = "";
      return;
    }
    this.selectedParticipanteId = p.participanteId;
    this.selectedParticipanteNombre = etiquetaParticipante(p);
  }
}

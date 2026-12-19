import { Injectable, inject } from '@angular/core';
import { HttpClient, HttpParams } from '@angular/common/http';
import { Observable } from 'rxjs';
import { map } from 'rxjs/operators';
import {
  Building,
  BuildingWithStats,
  CreateBuildingRequest,
  UpdateBuildingRequest,
  BuildingListResponse,
} from '../models';
import { environment } from '../../../environments/environment';

@Injectable({
  providedIn: 'root',
})
export class BuildingService {
  private http = inject(HttpClient);
  private apiUrl = `${environment.apiUrl}/buildings`;

  getBuildings(params?: {
    property_id?: number;
    active?: boolean;
  }): Observable<BuildingListResponse> {
    let httpParams = new HttpParams();
    if (params?.property_id) {
      httpParams = httpParams.set('property_id', params.property_id.toString());
    }
    if (params?.active !== undefined) {
      httpParams = httpParams.set('active', params.active.toString());
    }
    return this.http.get<BuildingListResponse>(this.apiUrl, { params: httpParams });
  }

  getBuildingsByProperty(
    propertyId: number,
    pagination?: { page?: number; page_size?: number; include_stats?: boolean }
  ): Observable<BuildingListResponse> {
    let params = new HttpParams();
    if (pagination?.page !== undefined) {
      params = params.set('page', pagination.page.toString());
    }
    if (pagination?.page_size !== undefined) {
      params = params.set('page_size', pagination.page_size.toString());
    }
    if (pagination?.include_stats) {
      params = params.set('include_stats', true);
    }
    return this.http.get<BuildingListResponse>(
      `${environment.apiUrl}/properties/${propertyId}/buildings`,
      { params }
    );
  }

  getBuilding(id: number): Observable<Building> {
    return this.http.get<Building>(`${this.apiUrl}/${id}`);
  }

  getBuildingWithStats(id: number): Observable<BuildingWithStats> {
    const params = new HttpParams().set('include_stats', 'true');
    return this.http
      .get<{ building: BuildingWithStats }>(`${this.apiUrl}/${id}`, { params })
      .pipe(map((res) => res.building));
  }

  createBuilding(building: CreateBuildingRequest): Observable<Building> {
    return this.http
      .post<{ building: Building }>(this.apiUrl, building)
      .pipe(map((res) => res.building));
  }

  updateBuilding(id: number, building: UpdateBuildingRequest): Observable<Building> {
    return this.http
      .put<{ building: Building }>(`${this.apiUrl}/${id}`, building)
      .pipe(map((res) => res.building));
  }

  deleteBuilding(id: number): Observable<void> {
    return this.http.delete<void>(`${this.apiUrl}/${id}`);
  }
}

<?xml version="1.0" encoding="UTF-8"?>
<!-- Runs the official FeRD Schematron for profile EXTENDED unchanged and only reports locations
     with prefixes (/rsm:CrossIndustryInvoice/...) instead of *:name[namespace-uri()=...]. -->
<xsl:stylesheet xmlns:xsl="http://www.w3.org/1999/XSL/Transform" version="1.0">
  <xsl:import href="../ferd/Schema/4_Factur-X_1.09.2_EXTENDED/_XSLT_EXTENDED/FACTUR-X_EXTENDED.xslt"/>
  <xsl:template match="*" mode="schematron-select-full-path">
    <xsl:apply-templates mode="schematron-get-full-path-3" select="."/>
  </xsl:template>
</xsl:stylesheet>
